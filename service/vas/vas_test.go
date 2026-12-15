package vas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

)

type testVASDep struct {
	dependency.Dep
	db     *ent.Client
	sp     setting.Provider
	logger logging.Logger
}

func (d *testVASDep) DBClient() *ent.Client           { return d.db }
func (d *testVASDep) SettingProvider() setting.Provider { return d.sp }
func (d *testVASDep) Logger() logging.Logger          { return d.logger }

func newTestVASDep(t *testing.T) (*testVASDep, *ent.User, *ent.Group, *ent.Group) {
	t.Helper()
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "vas.db")+"?_fk=1")
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	// Seed required settings
	defaults := map[string]string{
		"vas_enabled":              "1",
		"score_price":              "100",
		"share_score_rate":         "80",
		"ban_buffer_period":        "864000",
		"cron_notify_user":         "@every 1h",
		"default_group":            "1",
		"audit_log_events":         "[]",
		"audit_log_retention_days": "90",
		"payment":                  `{"currency":"CNY","currency_symbol":"¥","currency_unit":100,"providers":[{"id":"epay1","name":"EPay","type":"epay","enabled":true,"merchant":"1001","secret":"testsecret","endpoint":"https://pay.example.com/submit.php"}]}`,
		"storage_products":         `[{"id":"sp1","name":"100GB Pack","size":107374182400,"time":2592000,"price":1000,"score":10}]`,
		"group_sell_data":          `[{"id":"gp1","name":"VIP Monthly","group_id":2,"time":2592000,"price":2000,"score":20}]`,
	}
	for k, v := range defaults {
		require.NoError(t, db.Setting.Create().SetName(k).SetValue(v).Exec(ctx))
	}

	g1, err := db.Group.Create().SetName("Free").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	g2, err := db.Group.Create().SetName("VIP").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	u, err := db.User.Create().SetEmail("alice@example.com").SetNick("Alice").SetGroupID(g1.ID).SetScore(50).Save(ctx)
	require.NoError(t, err)

	l := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", l)
	sc := inventory.NewSettingClient(db, kv)
	sp := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(sc, nil)))
	return &testVASDep{db: db, sp: sp, logger: l}, u, g1, g2
}

func TestVASPointsOrderFulfillmentAndGroupExpiry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dep, u, g1, g2 := newTestVASDep(t)
	ctx := context.Background()

	w := httptest.NewRecorder()
	c, engine := gin.CreateTestContext(w)
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v4/vas/order", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	util.WithValue(c, inventory.UserCtx{}, u)

	// 1. Buy 100GB storage pack with 10 points
	res, err := CreateOrder(c, &CreateOrderRequest{
		Type:      "storage_pack",
		ProductID: "sp1",
		Num:       1,
		Method:    "points",
	})
	require.NoError(t, err)
	require.Equal(t, order.StatusFulfilled, res.Order.Status)
	require.Equal(t, int64(107374182400), TotalActiveStoragePackSize(ctx, dep.db, u.ID))

	// 2. Buy VIP group upgrade with 20 points
	res2, err := CreateOrder(c, &CreateOrderRequest{
		Type:      "group",
		ProductID: "gp1",
		Num:       1,
		Method:    "points",
	})
	require.NoError(t, err)
	require.Equal(t, order.StatusFulfilled, res2.Order.Status)

	fresh, err := dep.db.User.Get(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, 20, fresh.Score) // 50 - 10 - 20
	require.Equal(t, g2.ID, fresh.GroupUsers)
	require.NotNil(t, fresh.PreviousGroupID)
	require.Equal(t, g1.ID, *fresh.PreviousGroupID)
	require.NotNil(t, fresh.GroupExpires)

	// 3. Simulate group expiration and run maintenance routine
	past := time.Now().Add(-1 * time.Hour)
	require.NoError(t, dep.db.User.UpdateOneID(u.ID).SetGroupExpires(past).Exec(ctx))
	require.NoError(t, ProcessExpiredMembershipsAndQuotas(ctx, dep))

	downgraded, err := dep.db.User.Get(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, g1.ID, downgraded.GroupUsers)
	require.Nil(t, downgraded.GroupExpires)
	require.Nil(t, downgraded.PreviousGroupID)

	// 4. Verify audit events were recorded
	events, err := dep.db.AuditEvent.Query().All(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(events), 4)
}

func TestGiftCodeRedemption(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dep, u, _, _ := newTestVASDep(t)
	ctx := context.Background()

	_, err := dep.db.GiftCode.Create().
		SetCode("CR-TEST-100PTS").
		SetType("score").
		SetName("100 Bonus Points").
		SetQ(100).
		Save(ctx)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	c, engine := gin.CreateTestContext(w)
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v4/vas/redeem", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	util.WithValue(c, inventory.UserCtx{}, u)

	gc, err := RedeemGiftCode(c, "CR-TEST-100PTS")
	require.NoError(t, err)
	require.True(t, gc.Used)

	// Second redemption must fail
	_, err = RedeemGiftCode(c, "CR-TEST-100PTS")
	require.Error(t, err)

	fresh, err := dep.db.User.Get(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, 150, fresh.Score)
}

func TestComputeGatewaySignatureDeterministic(t *testing.T) {
	p := &setting.PaymentProviderConfig{Type: "epay", Secret: "mysecret"}
	u1 := buildProviderPaymentURL(p, "CR123", "Test", 1000, "CNY", 100, "https://site/cb")
	u2 := buildProviderPaymentURL(p, "CR123", "Test", 1000, "CNY", 100, "https://site/cb")
	require.Equal(t, u1, u2)
	require.Contains(t, u1, "sign=")
	require.Contains(t, u1, "sign_type=MD5")
	_ = types.OrderProps{}
}
