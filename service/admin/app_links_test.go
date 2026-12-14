package admin

import (
	"context"
	"encoding/json"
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
	"github.com/cloudreve/Cloudreve/v4/service/basic"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAppLinksSaveAndPublicConfig(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "links.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, key := range []string{"app_feedback", "app_forum"} {
		require.NoError(t, db.Setting.Create().SetName(key).SetValue("").Exec(ctx))
	}
	kv := cache.NewMemoStore("", logging.NewConsoleLogger(logging.LevelError))
	store := inventory.NewSettingClient(db, kv)
	provider := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(store, nil)))
	dep := dependency.NewDependency(dependency.WithSettingClient(store), dependency.WithSettingProvider(provider), dependency.WithKV(kv))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	// Warm both cached defaults before writing, to verify invalidation.
	require.Empty(t, provider.AppSetting(ctx).FeedbackLink)
	_, err := (&SetSettingService{Settings: map[string]string{"app_feedback": " https://example.com/help ", "app_forum": "http://example.com/forum"}}).SetSetting(c)
	require.NoError(t, err)
	got, err := (&basic.GetSettingService{Section: "app"}).GetSiteConfig(c)
	require.NoError(t, err)
	require.Equal(t, "https://example.com/help", got.AppFeedbackLink)
	require.Equal(t, "http://example.com/forum", got.AppForumLink)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)
	require.JSONEq(t, `{"app_feedback":"https://example.com/help","app_forum":"http://example.com/forum"}`, string(encoded))
	// Validation occurs before writing either setting.
	_, err = (&SetSettingService{Settings: map[string]string{"app_feedback": "https://new.example/", "app_forum": "javascript:alert(1)"}}).SetSetting(c)
	require.Error(t, err)
	got, err = (&basic.GetSettingService{Section: "app"}).GetSiteConfig(c)
	require.NoError(t, err)
	require.Equal(t, "https://example.com/help", got.AppFeedbackLink)
	require.Equal(t, "http://example.com/forum", got.AppForumLink)
	_, err = (&SetSettingService{Settings: map[string]string{"app_feedback": "", "app_forum": " "}}).SetSetting(c)
	require.NoError(t, err)
	got, err = (&basic.GetSettingService{Section: "app"}).GetSiteConfig(c)
	require.NoError(t, err)
	require.Empty(t, got.AppFeedbackLink)
	require.Empty(t, got.AppForumLink)
	encoded, err = json.Marshal(got)
	require.NoError(t, err)
	require.JSONEq(t, `{}`, string(encoded))
}
