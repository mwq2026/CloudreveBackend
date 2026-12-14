package dbfs

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	entfile "github.com/cloudreve/Cloudreve/v4/ent/file"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/stretchr/testify/require"
)

func TestInitFsCreatesDefaultSymbolics(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "default_symbolics.db"))
	t.Cleanup(func() { require.NoError(t, client.Close()) })

	policy, err := client.StoragePolicy.Create().
		SetName("local").
		SetType("local").
		SetDirNameRule("uploads").
		SetFileNameRule("{originname}").
		SetSettings(&types.PolicySetting{}).
		Save(ctx)
	require.NoError(t, err)

	group, err := client.Group.Create().
		SetName("users").
		SetPermissions(&boolset.BooleanSet{}).
		SetStoragePoliciesID(policy.ID).
		Save(ctx)
	require.NoError(t, err)

	owner, err := client.User.Create().
		SetEmail("owner@example.com").
		SetNick("owner").
		SetGroupID(group.ID).
		Save(ctx)
	require.NoError(t, err)

	newUser, err := client.User.Create().
		SetEmail("newuser@example.com").
		SetNick("newuser").
		SetGroupID(group.ID).
		Save(ctx)
	require.NoError(t, err)
	newUser.Edges.Group = group

	ownerRoot, err := client.File.Create().
		SetName(inventory.RootFolderName).
		SetOwnerID(owner.ID).
		SetType(int(types.FileTypeFolder)).
		Save(ctx)
	require.NoError(t, err)

	sharedFolder, err := client.File.Create().
		SetName("Welcome").
		SetOwnerID(owner.ID).
		SetParent(ownerRoot).
		SetType(int(types.FileTypeFolder)).
		Save(ctx)
	require.NoError(t, err)

	sharedFile, err := client.File.Create().
		SetName("Guide.pdf").
		SetOwnerID(owner.ID).
		SetParent(ownerRoot).
		SetType(int(types.FileTypeFile)).
		SetStoragePoliciesID(policy.ID).
		Save(ctx)
	require.NoError(t, err)

	subFolder, err := client.File.Create().
		SetName("Sub").
		SetOwnerID(owner.ID).
		SetParent(ownerRoot).
		SetType(int(types.FileTypeFolder)).
		Save(ctx)
	require.NoError(t, err)

	duplicateNameFile, err := client.File.Create().
		SetName("Guide.pdf").
		SetOwnerID(owner.ID).
		SetParent(subFolder).
		SetType(int(types.FileTypeFile)).
		SetStoragePoliciesID(policy.ID).
		Save(ctx)
	require.NoError(t, err)

	trashRoot, err := client.File.Create().
		SetName("trash-1").
		SetOwnerID(owner.ID).
		SetType(int(types.FileTypeFolder)).
		Save(ctx)
	require.NoError(t, err)

	trashedFile, err := client.File.Create().
		SetName("Deleted.txt").
		SetOwnerID(owner.ID).
		SetParent(trashRoot).
		SetType(int(types.FileTypeFile)).
		SetStoragePoliciesID(policy.ID).
		Save(ctx)
	require.NoError(t, err)

	folderShare, err := client.Share.Create().
		SetUser(owner).
		SetFile(sharedFolder).
		SetPassword("secret").
		Save(ctx)
	require.NoError(t, err)

	fileShare, err := client.Share.Create().
		SetUser(owner).
		SetFile(sharedFile).
		Save(ctx)
	require.NoError(t, err)

	dupFileShare, err := client.Share.Create().
		SetUser(owner).
		SetFile(duplicateNameFile).
		Save(ctx)
	require.NoError(t, err)

	expiredShare, err := client.Share.Create().
		SetUser(owner).
		SetFile(sharedFolder).
		SetExpires(time.Now().Add(-time.Hour)).
		Save(ctx)
	require.NoError(t, err)

	trashedShare, err := client.Share.Create().
		SetUser(owner).
		SetFile(trashedFile).
		Save(ctx)
	require.NoError(t, err)

	logger := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", logger)
	settingClient := inventory.NewSettingClient(client, kv)
	require.NoError(t, client.Setting.Create().
		SetName("default_symbolics").
		SetValue("["+
			intToStr(folderShare.ID)+","+
			intToStr(fileShare.ID)+","+
			intToStr(dupFileShare.ID)+","+
			intToStr(expiredShare.ID)+","+
			intToStr(trashedShare.ID)+",99999]").
		Exec(ctx))

	hasher, err := hashid.New("test-salt")
	require.NoError(t, err)
	d := &DBFS{
		user:                newUser,
		fileClient:          inventory.NewFileClient(client, conf.SQLiteDB, hasher),
		userClient:          inventory.NewUserClient(client),
		shareClient:         inventory.NewShareClient(client, conf.SQLiteDB, hasher),
		storagePolicyClient: inventory.NewStoragePolicyClient(client, kv),
		settingClient:       setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(settingClient, nil))),
		hasher:              hasher,
		l:                   logger,
	}

	require.NoError(t, d.initFs(ctx, newUser.ID))

	root, err := d.fileClient.Root(ctx, newUser)
	require.NoError(t, err)

	children, err := client.File.Query().
		Where(entfile.HasParentWith(entfile.ID(root.ID))).
		WithMetadata().
		All(ctx)
	require.NoError(t, err)
	require.Len(t, children, 3)

	byName := make(map[string]map[string]string, len(children))
	typesByName := make(map[string]int, len(children))
	for _, child := range children {
		require.True(t, child.IsSymbolic)
		meta := make(map[string]string, len(child.Edges.Metadata))
		for _, m := range child.Edges.Metadata {
			meta[m.Name] = m.Value
		}
		byName[child.Name] = meta
		typesByName[child.Name] = child.Type
	}

	ownerHash := hashid.EncodeUserID(hasher, owner.ID)
	require.Equal(t, int(types.FileTypeFolder), typesByName["Welcome"])
	require.Equal(t, fs.NewShareUri(hashid.EncodeShareID(hasher, folderShare.ID), "secret"), byName["Welcome"][MetadataSharedRedirect])
	require.Equal(t, ownerHash, byName["Welcome"][MetadataSharedOwner])

	require.Equal(t, int(types.FileTypeFile), typesByName["Guide.pdf"])
	expectedFileUri, err := fs.NewUriFromString(fs.NewShareUri(hashid.EncodeShareID(hasher, fileShare.ID), ""))
	require.NoError(t, err)
	require.Equal(t, expectedFileUri.Join("Guide.pdf").String(), byName["Guide.pdf"][MetadataSharedRedirect])
	require.Equal(t, ownerHash, byName["Guide.pdf"][MetadataSharedOwner])

	require.Equal(t, int(types.FileTypeFile), typesByName["Guide (2).pdf"])
	expectedDupUri, err := fs.NewUriFromString(fs.NewShareUri(hashid.EncodeShareID(hasher, dupFileShare.ID), ""))
	require.NoError(t, err)
	require.Equal(t, expectedDupUri.Join("Guide.pdf").String(), byName["Guide (2).pdf"][MetadataSharedRedirect])
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}