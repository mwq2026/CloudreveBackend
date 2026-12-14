package dbfs

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	entfile "github.com/cloudreve/Cloudreve/v4/ent/file"
	entuser "github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/eventhub"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/lock"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/stretchr/testify/require"
)

func TestAdminOpenAndManageUserFiles(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "admin.db")+"?_fk=1")
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	policy, err := client.StoragePolicy.Create().SetName("local").SetType("local").SetDirNameRule("uploads/{uid}").SetFileNameRule("{originname}").SetSettings(&types.PolicySetting{}).Save(ctx)
	require.NoError(t, err)
	adminPermissions := boolset.BooleanSet{1 << uint(types.GroupPermissionIsAdmin)}
	adminGroup, err := client.Group.Create().SetName("admins").SetPermissions(&adminPermissions).SetSettings(&types.GroupSetting{MaxWalkedFiles: 100}).SetStoragePoliciesID(policy.ID).Save(ctx)
	require.NoError(t, err)
	group, err := client.Group.Create().SetName("users").SetPermissions(&boolset.BooleanSet{}).SetSettings(&types.GroupSetting{MaxWalkedFiles: 100, TrashRetention: 3600}).SetMaxStorage(1000).SetStoragePoliciesID(policy.ID).Save(ctx)
	require.NoError(t, err)
	addUser := func(email string, g *ent.Group, status entuser.Status, used int64) *ent.User {
		u, e := client.User.Create().SetEmail(email).SetNick(email).SetGroupID(g.ID).SetStatus(status).SetStorage(used).Save(ctx)
		require.NoError(t, e)
		u.SetGroup(g)
		return u
	}
	admin := addUser("admin@example.com", adminGroup, entuser.StatusActive, 5)
	normal := addUser("normal@example.com", group, entuser.StatusActive, 0)
	owner := addUser("owner@example.com", group, entuser.StatusActive, 600)
	inactive := addUser("inactive@example.com", group, entuser.StatusInactive, 0)
	hasher, err := hashid.New("admin-files-test")
	require.NoError(t, err)
	logger := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", logger)
	users := inventory.NewUserClient(client)
	settings := setting.NewProvider(setting.NewKvSettingStore(kv, setting.NewDbSettingStore(inventory.NewSettingClient(client, kv), nil)))
	hub := eventhub.NewEventHub(users, inventory.NewFsEventClient(client, conf.SQLiteDB), settings)
	t.Cleanup(hub.Close)
	makeFS := func(actor *ent.User) *DBFS {
		d := NewDatabaseFS(actor, inventory.NewFileClient(client, conf.SQLiteDB, hasher), inventory.NewShareClient(client, conf.SQLiteDB, hasher), logger, lock.NewMemLS(hasher, logger), settings, inventory.NewStoragePolicyClient(client, kv), hasher, users, kv, kv, nil, nil, hub).(*DBFS)
		t.Cleanup(d.Recycle)
		return d
	}
	uri := func(u *ent.User) *fs.URI { return newMyIDUri(hashid.EncodeUserID(hasher, u.ID)) }
	ordinary := makeFS(normal)
	_, err = ordinary.Get(ctx, uri(owner))
	require.ErrorIs(t, err, ErrPermissionDenied)
	_, err = ordinary.Get(ctx, uri(inactive))
	require.ErrorIs(t, err, ErrPermissionDenied)
	// A denied request must not create another user's root.
	_, err = ordinary.fileClient.Root(ctx, owner)
	require.Error(t, err)
	adminFS := makeFS(admin)
	root, err := adminFS.Get(ctx, uri(owner))
	require.NoError(t, err)
	require.Equal(t, owner.ID, root.OwnerID())
	inactiveRoot, err := adminFS.Get(ctx, uri(inactive))
	require.NoError(t, err)
	require.Equal(t, inactive.ID, inactiveRoot.OwnerID())
	capacity, err := adminFS.Capacity(ctx, root.Owner())
	require.NoError(t, err)
	require.Equal(t, int64(600), capacity.Used)
	require.Equal(t, int64(1000), capacity.Total)
	folder, err := adminFS.Create(ctx, uri(owner).Join("folder"), types.FileTypeFolder)
	require.NoError(t, err)
	require.Equal(t, owner.ID, folder.OwnerID())
	renamed, _, err := adminFS.Rename(ctx, uri(owner).Join("folder"), "renamed")
	require.NoError(t, err)
	require.Equal(t, owner.ID, renamed.OwnerID())
	_, err = ordinary.Get(ctx, uri(owner).Join("renamed"))
	require.ErrorIs(t, err, ErrPermissionDenied)
	// An admin can manage each user's tree but cross-owner moves and copies must not corrupt ownership.
	_, err = adminFS.MoveOrCopy(ctx, []*fs.URI{uri(owner).Join("renamed")}, uri(inactive), false)
	require.Error(t, err)
	_, err = adminFS.MoveOrCopy(ctx, []*fs.URI{uri(owner).Join("renamed")}, uri(inactive), true)
	require.Error(t, err)
	stillThere, err := adminFS.Get(ctx, uri(owner).Join("renamed"))
	require.NoError(t, err)
	require.Equal(t, owner.ID, stillThere.OwnerID())

	// Upload validation and accounting use the destination owner, not the admin.
	require.NoError(t, adminFS.PreValidateUpload(ctx, uri(owner), fs.PreValidateFile{Name: "test.txt", Size: 100}))
	require.Error(t, adminFS.PreValidateUpload(ctx, uri(owner), fs.PreValidateFile{Name: "test.txt", Size: 500}))
	upload, err := adminFS.PrepareUpload(ctx, &fs.UploadRequest{Props: &fs.UploadProps{
		Uri: uri(owner).Join("test.txt"), Size: 100, UploadSessionID: "test-session", ExpireAt: time.Now().Add(time.Hour),
	}})
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("uploads/%d/test.txt", owner.ID), upload.Props.SavePath)
	placeholder, err := client.File.Get(ctx, upload.FileID)
	require.NoError(t, err)
	require.Equal(t, owner.ID, placeholder.OwnerID)
	updatedOwner, err := client.User.Get(ctx, owner.ID)
	require.NoError(t, err)
	require.Equal(t, int64(700), updatedOwner.Storage)
	updatedAdmin, err := client.User.Get(ctx, admin.ID)
	require.NoError(t, err)
	require.Equal(t, int64(5), updatedAdmin.Storage)

	// Soft deletion must retain the original owner and record the owner's restore URI.
	require.NoError(t, adminFS.SoftDelete(ctx, uri(owner).Join("renamed")))
	deleted, err := client.File.Query().Where(entfile.ID(renamed.ID())).WithMetadata().Only(ctx)
	require.NoError(t, err)
	require.Equal(t, owner.ID, deleted.OwnerID)
	restoreURI := ""
	for _, meta := range deleted.Edges.Metadata {
		if meta.Name == MetadataRestoreUri {
			restoreURI = meta.Value
		}
	}
	require.Equal(t, uri(owner).Join("renamed").String(), restoreURI)
}

func TestAdminPermissionRequiresLoadedGroup(t *testing.T) {
	require.False(t, isAdminUser(nil))
	require.False(t, isAdminUser(&ent.User{}))
	require.False(t, isAdminUser(&ent.User{Edges: ent.UserEdges{Group: &ent.Group{}}}))
}
