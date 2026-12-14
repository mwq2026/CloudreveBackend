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
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type nodesGroupDep struct {
	dependency.Dep
	groups inventory.GroupClient
}

func (d nodesGroupDep) GroupClient() inventory.GroupClient { return d.groups }

func TestGroupAllowedNodesSave(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "group.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	groups := inventory.NewGroupClient(db, conf.SQLite3DB, nil)
	dep := nodesGroupDep{groups: groups}
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	permissions := &boolset.BooleanSet{}
	boolset.Sets(map[types.GroupPermission]bool{types.GroupPermissionIsAdmin: true}, permissions)
	g := &ent.Group{Name: "group", Permissions: permissions, Settings: &types.GroupSetting{AllowedNodes: []int{2, 3, 2}, MaxWalkedFiles: 42}}
	created, err := (&UpsertGroupService{Group: g}).Create(c)
	require.NoError(t, err)
	require.Equal(t, []int{2, 3}, created.Group.Settings.AllowedNodes)
	saved, err := groups.GetByID(ctx, created.Group.ID)
	require.NoError(t, err)
	require.Equal(t, []int{2, 3}, saved.Settings.AllowedNodes)
	require.Equal(t, 42, saved.Settings.MaxWalkedFiles)
	saved.Settings.AllowedNodes = []int{0}
	_, err = (&UpsertGroupService{Group: saved}).Update(c)
	require.Error(t, err)
	saved, err = groups.GetByID(ctx, created.Group.ID)
	require.NoError(t, err)
	require.Equal(t, []int{2, 3}, saved.Settings.AllowedNodes)
	saved.Settings.AllowedNodes = []int{}
	_, err = (&UpsertGroupService{Group: saved}).Update(c)
	require.NoError(t, err)
	saved, err = groups.GetByID(ctx, created.Group.ID)
	require.NoError(t, err)
	require.Empty(t, saved.Settings.AllowedNodes)
	_, err = (&UpsertGroupService{Group: &ent.Group{Name: "bad", Permissions: &boolset.BooleanSet{}, Settings: &types.GroupSetting{AllowedNodes: []int{-1}}}}).Create(c)
	require.Error(t, err)
}
