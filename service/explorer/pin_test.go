package explorer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUnpinRejectsGroupDefaultPinnedShare(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "pin.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	group, err := db.Group.Create().SetName("members").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	u, err := db.User.Create().SetEmail("u@example.com").SetNick("u").SetGroupID(group.ID).
		SetSettings(&types.UserSetting{
			Pined: []types.PinedFile{{Uri: "cloudreve://my/Notes", Name: "Notes"}},
		}).Save(ctx)
	require.NoError(t, err)
	root, err := db.File.Create().SetName(inventory.RootFolderName).SetOwnerID(u.ID).SetType(int(types.FileTypeFolder)).Save(ctx)
	require.NoError(t, err)
	folder, err := db.File.Create().SetName("Shared").SetOwnerID(u.ID).SetParent(root).SetType(int(types.FileTypeFolder)).Save(ctx)
	require.NoError(t, err)
	share, err := db.Share.Create().SetUser(u).SetFile(folder).Save(ctx)
	require.NoError(t, err)

	group.Settings = &types.GroupSetting{DefaultPinned: []int{share.ID}}
	u.Edges.Group = group

	hasher, err := hashid.New("test-salt")
	require.NoError(t, err)
	dep := dependency.NewDependency(
		dependency.WithUserClient(inventory.NewUserClient(db)),
		dependency.WithShareClient(inventory.NewShareClient(db, conf.SQLiteDB, hasher)),
		dependency.WithHashIDEncoder(hasher),
	)
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodDelete, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	util.WithValue(c, inventory.UserCtx{}, u)

	groupShareUri := fs.NewShareUri(hashid.EncodeShareID(hasher, share.ID), "")
	err = (&PinFileService{Uri: groupShareUri}).UnpinFile(c)
	require.Error(t, err)
	var appErr serializer.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, serializer.CodeNoPermissionErr, appErr.Code)

	// User's own pin can still be unpinned normally.
	require.NoError(t, (&PinFileService{Uri: "cloudreve://my/Notes"}).UnpinFile(c))
	require.Empty(t, u.Settings.Pined)
}