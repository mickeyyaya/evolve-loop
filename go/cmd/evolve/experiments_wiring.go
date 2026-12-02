package main

import (
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func experimentOptions(pol policy.Policy, loadErr error, policyPath string) []core.Option {
	if loadErr != nil {
		return nil
	}
	return []core.Option{core.WithExperiments(pol, policyPath)}
}
