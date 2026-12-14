package user

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAnnouncementAcknowledgementPersistsPerUser(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "announcement.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	group, err := db.Group.Create().SetName("users").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	first, err := db.User.Create().SetEmail("first@example.test").SetNick("first").SetGroupID(group.ID).Save(ctx)
	require.NoError(t, err)
	second, err := db.User.Create().SetEmail("second@example.test").SetNick("second").SetGroupID(group.ID).Save(ctx)
	require.NoError(t, err)
	users := inventory.NewUserClient(db)
	dep := dependency.NewDependency(dependency.WithUserClient(users))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPatch, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	util.WithValue(c, inventory.UserCtx{}, first)
	revision := "7c895e25-a701-4c01-905c-de983f2c108d"
	require.NoError(t, (&PatchUserSetting{SeenAnnouncementRevision: &revision}).Patch(c))
	saved, err := users.GetByID(ctx, first.ID)
	require.NoError(t, err)
	require.Equal(t, revision, saved.Settings.SeenAnnouncementRevision)
	other, err := users.GetByID(ctx, second.ID)
	require.NoError(t, err)
	require.Empty(t, other.Settings.SeenAnnouncementRevision)
}
