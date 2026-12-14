package explorer

import (
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/stretchr/testify/require"
	"testing"
)

type uriFile struct {
	fs.File
	uri *fs.URI
}

func (f uriFile) Uri(bool) *fs.URI { return f.uri }
func TestAdminCanManageOnlyPersonalFilesystem(t *testing.T) {
	permissions := boolset.BooleanSet{1 << uint(types.GroupPermissionIsAdmin)}
	admin := &ent.User{Edges: ent.UserEdges{Group: &ent.Group{Permissions: &permissions}}}
	normal := &ent.User{Edges: ent.UserEdges{Group: &ent.Group{Permissions: &boolset.BooleanSet{}}}}
	my, err := fs.NewUriFromString("cloudreve://abc@my/folder")
	require.NoError(t, err)
	share, err := fs.NewUriFromString("cloudreve://abc@share/folder")
	require.NoError(t, err)
	require.True(t, adminCanManageFile(admin, uriFile{uri: my}))
	require.False(t, adminCanManageFile(normal, uriFile{uri: my}))
	require.False(t, adminCanManageFile(admin, uriFile{uri: share}))
	require.False(t, adminCanManageFile(nil, uriFile{uri: my}))
	require.False(t, adminCanManageFile(admin, nil))
	require.False(t, adminCanManageFile(admin, uriFile{}))
}
