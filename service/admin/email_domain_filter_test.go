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

func TestEmailDomainFilterAdminSaveAndCache(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "filter.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, pair := range []struct{ key, value string }{{"email_domain_filter_mode", "0"}, {"email_domain_filter_rules", ""}} {
		require.NoError(t, db.Setting.Create().SetName(pair.key).SetValue(pair.value).Exec(ctx))
	}
	kv := cache.NewMemoStore("", logging.NewConsoleLogger(logging.LevelError))
	settings := inventory.NewSettingClient(db, kv)
	provider := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(settings, nil)))
	dep := dependency.NewDependency(dependency.WithSettingClient(settings), dependency.WithKV(kv))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	require.True(t, provider.EmailDomainFilter(ctx).Allows("u@example.com")) // warm both entries
	save := func(values map[string]string) error {
		_, err := (&SetSettingService{Settings: values}).SetSetting(c)
		return err
	}
	require.NoError(t, save(map[string]string{"email_domain_filter_mode": "1", "email_domain_filter_rules": "example.com"}))
	require.True(t, provider.EmailDomainFilter(ctx).Allows("u@example.com"))
	require.False(t, provider.EmailDomainFilter(ctx).Allows("u@other.org"))
	require.Error(t, save(map[string]string{"email_domain_filter_mode": "9", "email_domain_filter_rules": "other.org"}))
	require.Error(t, save(map[string]string{"email_domain_filter_rules": "*.example.com"}))
	require.True(t, provider.EmailDomainFilter(ctx).Allows("u@example.com"))
	require.NoError(t, save(map[string]string{"email_domain_filter_rules": "other.org"}))
	require.True(t, provider.EmailDomainFilter(ctx).Allows("u@other.org"))
}
