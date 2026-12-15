package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/cloudreve/Cloudreve/v4/service/user"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type proTestDep struct {
	dependency.Dep
	db *ent.Client
	kv cache.Driver
	sp setting.Provider
}

func (d *proTestDep) DBClient() *ent.Client           { return d.db }
func (d *proTestDep) KV() cache.Driver                { return d.kv }
func (d *proTestDep) SettingProvider() setting.Provider { return d.sp }

func TestAdminProGiftCodesAuditAbuseAndSSO(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "admin_pro.db")+"?_fk=1")
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	for k, v := range map[string]string{
		"siteURL":         "https://drive.example.com",
		"oidc_enabled":    "1",
		"oidc_config":     `{"display_name":"Corp SSO","client_id":"cid","client_secret":"csec","endpoint":"https://sso.example.com","direct_sign_in":true,"auto_register":true}`,
		"logto_enabled":   "1",
		"logto_config":    `{"display_name":"Logto","client_id":"lid","endpoint":"https://logto.example.com"}`,
		"qq_login":        "0",
		"qq_login_config": `{}`,
	} {
		require.NoError(t, db.Setting.Create().SetName(k).SetValue(v).Exec(ctx))
	}

	l := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", l)
	sc := inventory.NewSettingClient(db, kv)
	sp := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(sc, nil)))
	dep := &proTestDep{db: db, kv: kv, sp: sp}

	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)

	// 1. Gift codes batch create/list/delete
	codes, err := CreateGiftCodes(c, &AdminCreateGiftCodesRequest{
		Type:  "score",
		Name:  "Promo 50",
		Q:     50,
		Count: 3,
	})
	require.NoError(t, err)
	require.Len(t, codes, 3)

	listed, err := ListGiftCodes(c, &AdminListGiftCodesRequest{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, 3, listed.Total)

	require.NoError(t, DeleteGiftCodes(c, []int{codes[0].ID}))
	listed2, err := ListGiftCodes(c, &AdminListGiftCodesRequest{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, 2, listed2.Total)

	// 2. Audit events list/filter/delete
	ev, err := db.AuditEvent.Create().SetEventType(5).SetUserEmail("bob@example.com").SetIP("1.2.3.4").SetTargetName("login").Save(ctx)
	require.NoError(t, err)
	evList, err := ListAuditEvents(c, &AdminListAuditEventsRequest{Page: 1, PageSize: 10, Keyword: "bob"})
	require.NoError(t, err)
	require.Equal(t, 1, evList.Total)
	require.NoError(t, DeleteAuditEvents(c, []int{ev.ID}))

	// 3. Abuse report resolve + delete target share
	g, err := db.Group.Create().SetName("Users").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	u, err := db.User.Create().SetEmail("owner@example.com").SetNick("Owner").SetGroupID(g.ID).Save(ctx)
	require.NoError(t, err)
	sh, err := db.Share.Create().SetUser(u).SetPrice(10).Save(ctx)
	require.NoError(t, err)
	rep, err := db.AbuseReport.Create().SetCategory(1).SetTargetType("share").SetTargetID(sh.ID).SetTargetName("Bad Share").Save(ctx)
	require.NoError(t, err)

	updatedRep, err := UpdateAbuseReport(c, rep.ID, &AdminUpdateAbuseReportRequest{
		Status:       "resolved",
		AdminNote:    "Removed share",
		DeleteTarget: true,
	})
	require.NoError(t, err)
	require.Equal(t, "resolved", string(updatedRep.Status))

	// 4. Sanitize AvailablePolicies
	grp := &ent.Group{Settings: &types.GroupSetting{AvailablePolicies: []int{2, 1, 2}}}
	require.NoError(t, sanitizeGroupAvailablePolicies(grp))
	require.Equal(t, []int{2, 1}, grp.Settings.AvailablePolicies)
	require.Error(t, sanitizeGroupAvailablePolicies(&ent.Group{Settings: &types.GroupSetting{AvailablePolicies: []int{0}}}))

	// 5. SSO providers & PrepareSSO
	providers := user.GetEnabledSSOProviders(c)
	require.Len(t, providers, 2)
	prep, err := user.PrepareSSO(c, "oidc")
	require.NoError(t, err)
	require.Contains(t, prep.URL, "https://sso.example.com/authorize?")
	require.Contains(t, prep.URL, "client_id=cid")
	require.NotEmpty(t, prep.State)
}
