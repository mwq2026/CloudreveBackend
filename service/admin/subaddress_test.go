package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSubAddressSettingSaveInvalidatesCache(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "subaddress.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Setting.Create().SetName("disable_sub_address_email").SetValue("0").Exec(ctx))
	kv := cache.NewMemoStore("", logging.NewConsoleLogger(logging.LevelError))
	settings := inventory.NewSettingClient(db, kv)
	provider := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(settings, nil)))
	dep := dependency.NewDependency(dependency.WithSettingClient(settings), dependency.WithKV(kv))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	require.False(t, provider.DisableSubAddressEmail(ctx)) // warm cache
	for _, tc := range []struct {
		value   string
		enabled bool
	}{{"1", true}, {"0", false}} {
		service := SetSettingService{Settings: map[string]string{"disable_sub_address_email": tc.value}}
		_, err := service.SetSetting(c)
		require.NoError(t, err)
		saved, err := settings.Get(ctx, "disable_sub_address_email")
		require.NoError(t, err)
		require.Equal(t, tc.value, saved)
		require.Equal(t, tc.enabled, provider.DisableSubAddressEmail(ctx))
	}
}
