package workflows

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/cluster"
	"github.com/stretchr/testify/require"
)

type allowedTestPool struct {
	cluster.NodePool
	got       []int
	preferred int
	err       error
}

func (p *allowedTestPool) Get(_ context.Context, _ types.NodeCapability, preferred int, allowed ...int) (cluster.Node, error) {
	p.got = append([]int(nil), allowed...)
	p.preferred = preferred
	if p.err != nil {
		return nil, p.err
	}
	return allowedTestNode{id: 2}, nil
}

type allowedTestNode struct {
	cluster.Node
	id int
}

func (n allowedTestNode) ID() int { return n.id }

type allowedTestUsers struct {
	inventory.UserClient
	user   *ent.User
	err    error
	loaded bool
}

func (u *allowedTestUsers) GetByID(ctx context.Context, _ int) (*ent.User, error) {
	u.loaded = ctx.Value(inventory.LoadUserGroup{}) == true
	return u.user, u.err
}

type allowedTestGroups struct {
	inventory.GroupClient
	group *ent.Group
	err   error
}

func (g allowedTestGroups) AnonymousGroup(context.Context) (*ent.Group, error) { return g.group, g.err }

type allowedTestDep struct {
	dependency.Dep
	pool   cluster.NodePool
	users  inventory.UserClient
	groups inventory.GroupClient
}

func (d allowedTestDep) NodePool(context.Context) (cluster.NodePool, error) { return d.pool, nil }
func (d allowedTestDep) UserClient() inventory.UserClient                   { return d.users }
func (d allowedTestDep) GroupClient() inventory.GroupClient                 { return d.groups }

func TestAllocateNodeUsesCurrentGroup(t *testing.T) {
	pool := &allowedTestPool{}
	users := &allowedTestUsers{user: &ent.User{ID: 1, Edges: ent.UserEdges{Group: &ent.Group{Settings: &types.GroupSetting{AllowedNodes: []int{2, 3}}}}}}
	dep := allowedTestDep{pool: pool, users: users}
	ctx := context.WithValue(context.Background(), inventory.UserCtx{}, &ent.User{ID: 1, Edges: ent.UserEdges{Group: &ent.Group{Settings: &types.GroupSetting{AllowedNodes: []int{9}}}}})
	state := &NodeState{}
	_, err := allocateNode(ctx, dep, state, types.NodeCapabilityRemoteDownload)
	require.NoError(t, err)
	require.True(t, users.loaded)
	require.Equal(t, []int{2, 3}, pool.got)
	require.Equal(t, 2, state.NodeID)
	users.user.Edges.Group.Settings.AllowedNodes = []int{3}
	pool.err = cluster.ErrNoAvailableNode
	_, err = allocateNode(ctx, dep, state, types.NodeCapabilityRemoteDownload)
	require.ErrorIs(t, err, cluster.ErrNoAvailableNode)
	require.Equal(t, []int{3}, pool.got)
	require.Equal(t, 2, pool.preferred)
	users.err = errors.New("db error")
	_, err = allocateNode(ctx, dep, state, types.NodeCapabilityRemoteDownload)
	require.Error(t, err)
	users.err = nil
	users.user = &ent.User{ID: 1}
	_, err = allocateNode(ctx, dep, state, types.NodeCapabilityRemoteDownload)
	require.Error(t, err)
	_, err = allocateNode(context.Background(), dep, state, types.NodeCapabilityRemoteDownload)
	require.Error(t, err)
}

func TestAllocateAnonymousNode(t *testing.T) {
	pool := &allowedTestPool{}
	dep := allowedTestDep{pool: pool, groups: allowedTestGroups{group: &ent.Group{Settings: &types.GroupSetting{AllowedNodes: []int{2}}}}}
	ctx := context.WithValue(context.Background(), inventory.UserCtx{}, &ent.User{ID: 0})
	_, err := allocateNode(ctx, dep, &NodeState{}, types.NodeCapabilityCreateArchive)
	require.NoError(t, err)
	require.Equal(t, []int{2}, pool.got)
}
