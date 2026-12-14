package user

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/stretchr/testify/require"
)

func TestResolveAndMergeGroupPinned(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "group_pinned.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	group, err := db.Group.Create().SetName("members").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	owner, err := db.User.Create().SetEmail("owner@example.com").SetNick("owner").SetGroupID(group.ID).Save(ctx)
	require.NoError(t, err)
	root, err := db.File.Create().SetName(inventory.RootFolderName).SetOwnerID(owner.ID).SetType(int(types.FileTypeFolder)).Save(ctx)
	require.NoError(t, err)
	folderA, err := db.File.Create().SetName("TeamDocs").SetOwnerID(owner.ID).SetParent(root).SetType(int(types.FileTypeFolder)).Save(ctx)
	require.NoError(t, err)

	validShare, err := db.Share.Create().SetUser(owner).SetFile(folderA).SetPassword("pw").Save(ctx)
	require.NoError(t, err)
	expiredShare, err := db.Share.Create().SetUser(owner).SetFile(folderA).SetExpires(time.Now().Add(-time.Hour)).Save(ctx)
	require.NoError(t, err)

	group.Settings = &types.GroupSetting{
		DefaultPinned: []int{validShare.ID, expiredShare.ID, validShare.ID, 99999},
	}

	hasher, err := hashid.New("test-salt")
	require.NoError(t, err)
	shareClient := inventory.NewShareClient(db, conf.SQLiteDB, hasher)

	resolved := ResolveGroupPinned(ctx, shareClient, hasher, group)
	expectedUri := fs.NewShareUri(hashid.EncodeShareID(hasher, validShare.ID), "pw")
	require.Equal(t, []types.PinedFile{
		{Uri: expectedUri, Name: "TeamDocs", ReadOnly: true},
	}, resolved)

	merged := MergePinned(resolved, []types.PinedFile{
		{Uri: expectedUri, Name: "Duplicate"},
		{Uri: "cloudreve://my/Notes", Name: "Notes"},
	})
	require.Equal(t, []types.PinedFile{
		{Uri: expectedUri, Name: "TeamDocs", ReadOnly: true},
		{Uri: "cloudreve://my/Notes", Name: "Notes", ReadOnly: false},
	}, merged)
}