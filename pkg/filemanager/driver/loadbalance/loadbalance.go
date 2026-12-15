package loadbalance

import (
	"errors"
	"math/rand"
	"sync"
	"sync/atomic"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
)

var (
	ErrNoSubPolicies  = errors.New("load balance policy has no valid sub-policies")
	ErrNestedCycle    = errors.New("load balance policy cannot reference another load_balance policy")
	roundRobinCounter sync.Map // map[int]*atomic.Uint64
)

// SelectSubPolicy resolves a concrete sub-policy ID from a load_balance storage policy.
func SelectSubPolicy(lbPolicy *ent.StoragePolicy, subPolicies map[int]*ent.StoragePolicy) (*ent.StoragePolicy, error) {
	if lbPolicy == nil || lbPolicy.Type != types.PolicyTypeLoadBalance {
		return lbPolicy, nil
	}
	if lbPolicy.Settings == nil || len(lbPolicy.Settings.LoadBalancePolicies) == 0 {
		return nil, ErrNoSubPolicies
	}

	type candidate struct {
		policy *ent.StoragePolicy
		weight int
	}
	candidates := make([]candidate, 0, len(lbPolicy.Settings.LoadBalancePolicies))
	totalWeight := 0
	for _, item := range lbPolicy.Settings.LoadBalancePolicies {
		sp, ok := subPolicies[item.PolicyID]
		if !ok || sp == nil {
			continue
		}
		if sp.Type == types.PolicyTypeLoadBalance {
			return nil, ErrNestedCycle
		}
		w := item.Weight
		if w <= 0 {
			w = 1
		}
		candidates = append(candidates, candidate{policy: sp, weight: w})
		totalWeight += w
	}
	if len(candidates) == 0 {
		return nil, ErrNoSubPolicies
	}

	strategy := lbPolicy.Settings.LoadBalanceStrategy
	if strategy == "" {
		strategy = "weighted"
	}

	switch strategy {
	case "round_robin":
		val, _ := roundRobinCounter.LoadOrStore(lbPolicy.ID, &atomic.Uint64{})
		idx := val.(*atomic.Uint64).Add(1) - 1
		return candidates[idx%uint64(len(candidates))].policy, nil
	case "random":
		return candidates[rand.Intn(len(candidates))].policy, nil
	default: // weighted
		r := rand.Intn(totalWeight)
		acc := 0
		for _, c := range candidates {
			acc += c.weight
			if r < acc {
				return c.policy, nil
			}
		}
		return candidates[0].policy, nil
	}
}
