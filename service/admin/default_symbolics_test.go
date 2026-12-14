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

func TestSetDefaultSymbolicsValidatesAndClearsCache(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "default_symbolics.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Setting.Create().SetName("default_symbolics").SetValue("[]").Exec(ctx))

	logger := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", logger)
	settings := inventory.NewSettingClient(db, kv)
	provider := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(settings, nil)))
	dep := dependency.NewDependency(dependency.WithSettingClient(settings), dependency.WithKV(kv))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)

	require.Empty(t, provider.DefaultSymbolics(ctx))

	_, err := (&SetSettingService{Settings: map[string]string{"default_symbolics": "[10, 20]"}}).SetSetting(c)
	require.NoError(t, err)
	require.Equal(t, []int{10, 20}, provider.DefaultSymbolics(ctx))

	for _, bad := range []string{"[0]", `["abc"]`, "not-json"} {
		_, err = (&SetSettingService{Settings: map[string]string{"default_symbolics": bad}}).SetSetting(c)
		require.Error(t, err, bad)
	}
	require.Equal(t, []int{10, 20}, provider.DefaultSymbolics(ctx))
}