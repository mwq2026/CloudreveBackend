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
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/require"
)

func TestAnnouncementRevisionChangesOnlyWithContent(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "announcement.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, key := range []string{"site_announcement", "site_announcement_revision"} {
		require.NoError(t, db.Setting.Create().SetName(key).SetValue("").Exec(ctx))
	}
	logger := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", logger)
	settings := inventory.NewSettingClient(db, kv)
	dep := dependency.NewDependency(dependency.WithSettingClient(settings), dependency.WithKV(kv))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)

	save := func(text string) string {
		t.Helper()
		service := SetSettingService{Settings: map[string]string{"site_announcement": text}}
		_, err := service.SetSetting(c)
		require.NoError(t, err)
		revision, err := settings.Get(ctx, "site_announcement_revision")
		require.NoError(t, err)
		return revision
	}
	first := save("Hello")
	_, err := uuid.FromString(first)
	require.NoError(t, err)
	require.Equal(t, first, save("Hello"))
	second := save("Another")
	require.NotEqual(t, first, second)
	third := save("")
	require.NotEqual(t, second, third)
	require.NotEqual(t, first, save("Hello"))

	// Caller-supplied site_announcement_revision must not overwrite the managed revision.
	before, err := settings.Get(ctx, "site_announcement_revision")
	require.NoError(t, err)
	_, err = (&SetSettingService{Settings: map[string]string{"site_announcement_revision": "forged-rev"}}).SetSetting(c)
	require.NoError(t, err)
	after, err := settings.Get(ctx, "site_announcement_revision")
	require.NoError(t, err)
	require.Equal(t, before, after)
}
