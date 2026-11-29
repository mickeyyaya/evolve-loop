package main

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
)

var planeWriteLockWait = 30 * time.Second

type shipRunner func(ctx context.Context, opts ship.Options) (ship.RunResult, error)

func flushingPlaneOf(repo integration.Repo, stderr io.Writer, run shipRunner) integration.FlushingPlane {
	root := repo.Dir
	return integration.FlushingPlane{
		Repo: repo,
		Next: integration.PlaneOf(repo),
		Prover: integration.BookkeepingProverFunc(func(ctx context.Context, shas []string) []string {
			return ship.ProveBookkeeping(ctx, root, shas)
		}),
		Push: integration.PlanePusherFunc(func(ctx context.Context) error {
			return pushLocalOnlyThroughShip(ctx, root, stderr, run)
		}),
		Lock: planeWriteLock(root),
	}
}

func planeWriteLock(root string) func(context.Context) (func(), error) {
	return func(ctx context.Context) (func(), error) {
		return planeWriteLockWithin(root, planeWriteLockWait, func() {})(ctx)
	}
}

func planeWriteLockWithin(root string, wait time.Duration, onSettled func()) func(context.Context) (func(), error) {
	return func(ctx context.Context) (func(), error) {
		return flock.LockWithinContext(ctx, flock.ShipLockPath(root), wait, onSettled)
	}
}

func pushLocalOnlyThroughShip(ctx context.Context, root string, stderr io.Writer, run shipRunner) error {
	res, err := run(ctx, ship.Options{PushOnly: true, ProjectRoot: root, Stdout: stderr, Stderr: stderr})
	if err == nil {
		return nil
	}
	switch landing.RepairOutcome(res.RepairOutcome) {
	case landing.RepairNeedsRebind, landing.RepairNeedsReaudit:
		return errors.Join(integration.ErrOriginMovedAgain, err)
	}
	return err
}
