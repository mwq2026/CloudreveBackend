package loadbalance

import (
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/stretchr/testify/require"
)

func TestSelectSubPolicyRoundRobin(t *testing.T) {
	p1 := &ent.StoragePolicy{ID: 1, Name: "Local-1", Type: types.PolicyTypeLocal}
	p2 := &ent.StoragePolicy{ID: 2, Name: "S3-2", Type: types.PolicyTypeS3}
	lb := &ent.StoragePolicy{
		ID:   10,
		Name: "LB-RR",
		Type: types.PolicyTypeLoadBalance,
		Settings: &types.PolicySetting{
			LoadBalanceStrategy: "round_robin",
			LoadBalancePolicies: []types.LoadBalancePolicy{
				{PolicyID: 1, Weight: 1},
				{PolicyID: 2, Weight: 1},
			},
		},
	}
	sub := map[int]*ent.StoragePolicy{1: p1, 2: p2}
	first, err := SelectSubPolicy(lb, sub)
	require.NoError(t, err)
	second, err := SelectSubPolicy(lb, sub)
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID)
}

func TestSelectSubPolicyRejectsNestedCycle(t *testing.T) {
	nested := &ent.StoragePolicy{ID: 2, Name: "Nested-LB", Type: types.PolicyTypeLoadBalance}
	lb := &ent.StoragePolicy{
		ID:   11,
		Name: "LB-Outer",
		Type: types.PolicyTypeLoadBalance,
		Settings: &types.PolicySetting{
			LoadBalancePolicies: []types.LoadBalancePolicy{{PolicyID: 2, Weight: 1}},
		},
	}
	_, err := SelectSubPolicy(lb, map[int]*ent.StoragePolicy{2: nested})
	require.ErrorIs(t, err, ErrNestedCycle)
}

func TestSelectSubPolicyWeightedAndEmpty(t *testing.T) {
	lbEmpty := &ent.StoragePolicy{ID: 12, Type: types.PolicyTypeLoadBalance, Settings: &types.PolicySetting{}}
	_, err := SelectSubPolicy(lbEmpty, map[int]*ent.StoragePolicy{})
	require.ErrorIs(t, err, ErrNoSubPolicies)

	p1 := &ent.StoragePolicy{ID: 1, Type: types.PolicyTypeLocal}
	lbWeighted := &ent.StoragePolicy{
		ID:   13,
		Type: types.PolicyTypeLoadBalance,
		Settings: &types.PolicySetting{
			LoadBalanceStrategy: "weighted",
			LoadBalancePolicies: []types.LoadBalancePolicy{{PolicyID: 1, Weight: 10}},
		},
	}
	got, err := SelectSubPolicy(lbWeighted, map[int]*ent.StoragePolicy{1: p1})
	require.NoError(t, err)
	require.Equal(t, 1, got.ID)
}
