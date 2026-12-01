package main

import (
	"context"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type poolIDKey struct{}

func withPoolID(ctx context.Context, pool int) context.Context {
	return context.WithValue(ctx, poolIDKey{}, pool)
}

func poolIDOf(ctx context.Context) int {
	pool, _ := ctx.Value(poolIDKey{}).(int)
	return pool
}

func (b *loopBatchCoordinator) planPool(depth int) poolPlanFn {
	if b.poolPlan != nil {
		return b.poolPlan(depth)
	}
	return poolPlanner{cfg: b.cfg, storage: b.deps.Storage, stderr: b.stderr, signals: b.deps.Signals}.plan(depth)
}

func (b *loopBatchCoordinator) rotationPorts() *orchestrator.RotationPorts {
	return &orchestrator.RotationPorts{Stage: b.continuousStage, Integration: b.integrationStage, FirstEnforce: b.firstEnforcePool}
}

func (b *loopBatchCoordinator) continuousStage() (string, error) {
	p, err := policy.Load(filepath.Join(b.cfg.EvolveDir, "policy.json"))
	if err != nil {
		return "", err
	}
	return p.FleetConfig().Orchestrator.ContinuousStage(), nil
}

func (b *loopBatchCoordinator) firstEnforcePool(pool int) (bool, error) {
	by, held, err := integration.HeldBy(b.waveStoreOf(), 0)
	return held && by == pool, err
}
