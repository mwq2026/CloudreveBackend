package cluster

import (
	"context"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/node"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/stretchr/testify/require"
)

type stubPoolNode struct {
	Node
	id int
}

func (n stubPoolNode) ID() int      { return n.id }
func (n stubPoolNode) Name() string { return "node" }

func TestAllowedNodes(t *testing.T) {
	capability := types.NodeCapabilityRemoteDownload
	pool := &weightedNodePool{nodes: map[types.NodeCapability][]*nodeItem{capability: {
		{node: stubPoolNode{id: 1}, weight: 1}, {node: stubPoolNode{id: 2}, weight: 2}, {node: stubPoolNode{id: 3}, weight: 1},
	}}}
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		n, err := pool.Get(ctx, capability, 0, 2, 3)
		require.NoError(t, err)
		require.Contains(t, []int{2, 3}, n.ID())
	}
	n, err := pool.Get(ctx, capability, 2, 2, 3)
	require.NoError(t, err)
	require.Equal(t, 2, n.ID())
	_, err = pool.Get(ctx, capability, 1, 2, 3)
	require.ErrorIs(t, err, ErrNoAvailableNode)
	_, err = pool.Get(ctx, capability, 0, 4)
	require.ErrorIs(t, err, ErrNoAvailableNode)
	_, err = pool.Get(ctx, types.NodeCapabilityExtractArchive, 0, 2)
	require.ErrorIs(t, err, ErrNoAvailableNode)
	n, err = pool.Get(ctx, capability, 1)
	require.NoError(t, err)
	require.Equal(t, 1, n.ID())
}

func TestUpsertDoesNotAddInactiveNode(t *testing.T) {
	pool := &weightedNodePool{nodes: map[types.NodeCapability][]*nodeItem{}}
	pool.Upsert(context.Background(), &ent.Node{ID: 1, Name: "suspended", Status: node.StatusSuspended})
	_, err := pool.Get(context.Background(), types.NodeCapabilityNone, 0)
	require.ErrorIs(t, err, ErrNoAvailableNode)
}

type poolTestConfig struct{ conf.ConfigProvider }

func (poolTestConfig) System() *conf.System { return &conf.System{} }

func TestUpsertUpdatesWeightAndRemovesSuspended(t *testing.T) {
	pool := &weightedNodePool{conf: poolTestConfig{}, nodes: map[types.NodeCapability][]*nodeItem{}}
	n := &ent.Node{ID: 1, Name: "master", Type: node.TypeMaster, Status: node.StatusActive, Weight: 2}
	pool.Upsert(context.Background(), n)
	require.Len(t, pool.nodes[types.NodeCapabilityNone], 1)
	require.Equal(t, 2, pool.nodes[types.NodeCapabilityNone][0].weight)
	n.Weight = 7
	pool.Upsert(context.Background(), n)
	require.Equal(t, 7, pool.nodes[types.NodeCapabilityNone][0].weight)
	n.Status = node.StatusSuspended
	pool.Upsert(context.Background(), n)
	require.Empty(t, pool.nodes[types.NodeCapabilityNone])
}
