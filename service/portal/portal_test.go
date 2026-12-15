package portal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/middleware"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs/dbfs"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	portalsvc "github.com/cloudreve/Cloudreve/v4/service/portal"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type portalTestDep struct {
	dependency.Dep
	db *ent.Client
}

func (d *portalTestDep) DBClient() *ent.Client {
	return d.db
}

func setupPortalTestDB(t *testing.T) (*ent.Client, *portalTestDep, *ent.User, *ent.File) {
	t.Helper()
	client := enttest.Open(t, "sqlite3", "file:portaltest?mode=memory&cache=shared&_fk=1")
	t.Cleanup(func() { _ = client.Close() })

	ctx := context.Background()
	pol, err := client.StoragePolicy.Create().
		SetName("Local").
		SetType(string(types.PolicyTypeLocal)).
		SetDirNameRule("uploads").
		SetFileNameRule("{originname}").
		SetSettings(&types.PolicySetting{}).
		Save(ctx)
	require.NoError(t, err)

	perms := &boolset.BooleanSet{}
	boolset.Sets(map[int]bool{int(types.GroupPermissionIsAdmin): true}, perms)
	grp, err := client.Group.Create().
		SetName("Admin").
		SetMaxStorage(1024 * 1024).
		SetPermissions(perms).
		SetSettings(&types.GroupSetting{}).
		SetStoragePoliciesID(pol.ID).
		Save(ctx)
	require.NoError(t, err)

	u, err := client.User.Create().
		SetEmail("admin@example.com").
		SetNick("Admin").
		SetStatus(user.StatusActive).
		SetRole(user.RoleStandard).
		SetGroupID(grp.ID).
		SetSettings(&types.UserSetting{}).
		Save(ctx)
	require.NoError(t, err)

	f, err := client.File.Create().
		SetName("handbook.pdf").
		SetType(int(types.FileTypeFile)).
		SetOwnerID(u.ID).
		SetSize(2048).
		SetPrimaryEntity(1).
		SetStoragePolicyFiles(pol.ID).
		Save(ctx)
	require.NoError(t, err)

	return client, &portalTestDep{db: client}, u, f
}

func TestPortalGroupsAndItemsLifecycle(t *testing.T) {
	ctx := context.Background()
	_, dep, _, f := setupPortalTestDB(t)

	// 1. Create enabled & disabled groups
	enabled := true
	disabled := false
	g1, err := portalsvc.AdminCreateGroup(ctx, dep, &portalsvc.UpsertPortalGroupRequest{
		Name:        "Product Manuals",
		Description: "Official PDFs",
		SortOrder:   1,
		Enabled:     &enabled,
	})
	require.NoError(t, err)
	require.Equal(t, "Product Manuals", g1.Name)

	g2, err := portalsvc.AdminCreateGroup(ctx, dep, &portalsvc.UpsertPortalGroupRequest{
		Name:      "Internal Drafts",
		SortOrder: 2,
		Enabled:   &disabled,
	})
	require.NoError(t, err)

	// 2. Search uploaded files
	searchRes, err := portalsvc.AdminSearchFiles(ctx, dep, "handbook", "document", 1, 20)
	require.NoError(t, err)
	require.Equal(t, 1, searchRes.Total)
	require.Equal(t, "handbook.pdf", searchRes.Files[0].Name)

	// 3. Assign file to group (with deduplication)
	allowDL := true
	items, err := portalsvc.AdminAddItems(ctx, dep, g1.ID, &portalsvc.AddPortalItemsRequest{
		FileIDs:       []int{f.ID, f.ID},
		DisplayName:   "2026 User Handbook.pdf",
		AllowDownload: &allowDL,
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "2026 User Handbook.pdf", items[0].DisplayName)
	require.True(t, items[0].AllowDownload)
	require.NotEmpty(t, items[0].DownloadURL)

	// 4. Public list returns only enabled group
	pubGroups, err := portalsvc.ListPublicGroups(ctx, dep)
	require.NoError(t, err)
	require.Len(t, pubGroups, 1)
	require.Equal(t, g1.ID, pubGroups[0].ID)
	require.Len(t, pubGroups[0].Items, 1)

	// 5. Update item to disallow download
	noDL := false
	updatedItem, err := portalsvc.AdminUpdateItem(ctx, dep, items[0].ID, &portalsvc.UpdatePortalItemRequest{
		AllowDownload: &noDL,
	})
	require.NoError(t, err)
	require.False(t, updatedItem.AllowDownload)
	require.Empty(t, updatedItem.DownloadURL)

	// 6. Admin list returns both enabled & disabled groups
	adminGroups, err := portalsvc.AdminListGroups(ctx, dep)
	require.NoError(t, err)
	require.Len(t, adminGroups, 2)

	// 7. Delete group cascades items without deleting underlying file
	require.NoError(t, portalsvc.AdminDeleteGroup(ctx, dep, g1.ID))
	require.NoError(t, portalsvc.AdminDeleteGroup(ctx, dep, g2.ID))
	stillThere, err := dep.DBClient().File.Get(ctx, f.ID)
	require.NoError(t, err)
	require.Equal(t, "handbook.pdf", stillThere.Name)
}

func TestDisallowPreviewViewerMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.ContextWithFallback = true
	r.Use(func(c *gin.Context) {
		role := user.Role(c.GetHeader("X-Test-Role"))
		util.WithValue(c, inventory.UserCtx{}, &ent.User{ID: 2, Role: role})
		c.Next()
	})
	r.GET("/api/v4/file", middleware.DisallowPreviewViewer(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 0})
	})

	// Preview viewer blocked
	req := httptest.NewRequest(http.MethodGet, "/api/v4/file", nil)
	req.Header.Set("X-Test-Role", string(user.RolePreviewViewer))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Contains(t, w.Body.String(), "Preview viewer accounts can only access the file preview board")

	// Standard user allowed
	req2 := httptest.NewRequest(http.MethodGet, "/api/v4/file", nil)
	req2.Header.Set("X-Test-Role", string(user.RoleStandard))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	require.Contains(t, w2.Body.String(), `"code":0`)
}

func TestCapacityIncludesActiveStoragePacks(t *testing.T) {
	ctx := context.Background()
	client, _, u, _ := setupPortalTestDB(t)
	u, err := client.User.Query().Where(user.IDEQ(u.ID)).WithGroup().Only(ctx)
	require.NoError(t, err)

	// Active storage pack (+5000 bytes) & expired storage pack (ignored)
	_, err = client.StoragePack.Create().
		SetUserID(u.ID).
		SetName("Extra 5KB").
		SetSize(5000).
		SetActiveTime(time.Now().Add(-time.Hour)).SetExpiredTime(time.Now().Add(24 * time.Hour)).
		Save(ctx)
	require.NoError(t, err)
	_, err = client.StoragePack.Create().
		SetUserID(u.ID).
		SetName("Expired 9KB").
		SetSize(9000).
		SetActiveTime(time.Now().Add(-48 * time.Hour)).SetExpiredTime(time.Now().Add(-24 * time.Hour)).
		Save(ctx)
	require.NoError(t, err)

	userClient := inventory.NewUserClient(client)
	fsImpl := dbfs.NewDatabaseFS(u, nil, nil, nil, nil, nil, nil, nil, userClient, nil, nil, nil, nil, nil)
	capInfo, err := fsImpl.Capacity(ctx, u)
	require.NoError(t, err)
	require.Equal(t, int64(1024*1024+5000), capInfo.Total)

	// Silence unused os/filepath imports check
	_ = filepath.Clean(os.TempDir())
}

func TestPortalBatchMovePinAndReorder(t *testing.T) {
	ctx := context.Background()
	_, dep, _, f := setupPortalTestDB(t)

	enabled := true
	g1, err := portalsvc.AdminCreateGroup(ctx, dep, &portalsvc.UpsertPortalGroupRequest{
		Name:     "Group A",
		Category: "产品文档",
		Color:    "#2563eb",
		Enabled:  &enabled,
	})
	require.NoError(t, err)
	require.Equal(t, "产品文档", g1.Category)

	g2, err := portalsvc.AdminCreateGroup(ctx, dep, &portalsvc.UpsertPortalGroupRequest{
		Name:     "Group B",
		Category: "培训资料",
		Enabled:  &enabled,
	})
	require.NoError(t, err)

	// Reorder groups: g2 first, g1 second
	require.NoError(t, portalsvc.AdminReorderGroups(ctx, dep, []int{g2.ID, g1.ID}))
	listed, err := portalsvc.AdminListGroups(ctx, dep)
	require.NoError(t, err)
	require.Equal(t, g2.ID, listed[0].ID)

	items, err := portalsvc.AdminAddItems(ctx, dep, g1.ID, &portalsvc.AddPortalItemsRequest{
		FileIDs: []int{f.ID},
		Tags:    []string{"官方", "PDF"},
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, []string{"官方", "PDF"}, items[0].Tags)

	// Batch pin + batch move to g2
	pinTrue := true
	n, err := portalsvc.AdminBatchItems(ctx, dep, &portalsvc.BatchPortalItemsRequest{
		ItemIDs: []int{items[0].ID},
		Action:  "pin",
		Pinned:  &pinTrue,
	})
	require.NoError(t, err)
	require.Equal(t, 1, n)

	n, err = portalsvc.AdminBatchItems(ctx, dep, &portalsvc.BatchPortalItemsRequest{
		ItemIDs:       []int{items[0].ID},
		Action:        "move",
		TargetGroupID: g2.ID,
	})
	require.NoError(t, err)
	require.Equal(t, 1, n)

	pub, err := portalsvc.ListPublicGroups(ctx, dep)
	require.NoError(t, err)
	require.Equal(t, g2.ID, pub[0].ID)
	require.Len(t, pub[0].Items, 1)
	require.True(t, pub[0].Items[0].Pinned)
}
