package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/loopwave"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type poolPlanFn func(ctx context.Context, waveIndex int) ([]fleet.Todo, error)

type poolPlanAt func(depth int) poolPlanFn

type poolSupplyFn func(held []fleet.Todo) ([]fleet.Todo, error)

type poolRunFn func(ctx context.Context, backlog []fleet.Todo, resupply poolSupplyFn) []fleet.Result

type poolPreflightError struct {
	wave int
	err  error
}

func (e *poolPreflightError) Error() string {
	return fmt.Sprintf("pool %d: control-plane preflight: %v", e.wave, e.err)
}

func (e *poolPreflightError) Unwrap() error { return e.err }

func liveWidthFile(evolveDir string) string {
	return filepath.Join(evolveDir, lanebudget.LiveWidthFile)
}

type poolControl struct {
	hold   fleet.Hold
	halted func() bool
}

type rollingPoolOpts struct {
	launch    fleet.LaunchFn
	widthFile string
	ctl       poolControl
}

func rollingPool(fc policy.FleetConfig, opts rollingPoolOpts) poolRunFn {
	return func(ctx context.Context, backlog []fleet.Todo, _ poolSupplyFn) []fleet.Result {
		cfg := fleet.PoolConfig{Target: fc.Count, Concurrency: fc.Concurrency, LiveWidthFile: opts.widthFile, Hold: opts.ctl.hold, Halted: opts.ctl.halted}
		return fleet.RunPool(ctx, cfg, backlog, opts.launch, nil)
	}
}

func dispatchPoolIteration(ctx context.Context, fc policy.FleetConfig, preflight func() error, planFn poolPlanFn, launch fleet.LaunchFn, waveIndex int) (ran bool, results []fleet.Result, err error) {
	return planAndRunPool(ctx, fc, preflight, func(int) poolPlanFn { return planFn }, rollingPool(fc, rollingPoolOpts{launch: launch}), waveIndex)
}

func planAndRunPool(ctx context.Context, fc policy.FleetConfig, preflight func() error, plan poolPlanAt, run poolRunFn, waveIndex int) (ran bool, results []fleet.Result, err error) {
	if !loopwave.ShouldRunPool(fc) {
		return false, nil, nil
	}
	if err := preflight(); err != nil {
		return false, nil, &poolPreflightError{wave: waveIndex, err: err}
	}
	depth := loopwave.PoolSupply(fc)
	backlog, err := plan(depth)(ctx, waveIndex)
	if err != nil {
		return false, nil, fmt.Errorf("pool %d: backlog plan: %w", waveIndex, err)
	}
	if len(backlog) == 0 {
		return false, nil, nil
	}
	resupply := func(held []fleet.Todo) ([]fleet.Todo, error) { return plan(depth+len(held))(ctx, waveIndex) }
	return true, run(ctx, backlog, resupply), nil
}

type poolPlanner struct {
	cfg     loopConfig
	storage core.Storage
	stderr  io.Writer
	signals *signalcenter.Center
}

func (pp poolPlanner) plan(count int) poolPlanFn {
	cfg, stderr := pp.cfg, pp.stderr
	wavePlan := productionWavePlanFn(cfg, pp.storage, count, stderr)
	return func(ctx context.Context, waveIndex int) ([]fleet.Todo, error) {
		decisionJSON, cardPackages, err := wavePlan(ctx, waveIndex)
		if err != nil {
			return nil, err
		}
		todos, _, err := fleet.TodosFromTriage(decisionJSON, cardPackages, consoleRoutedResolver(cfg, stderr))
		paused, perr := core.PausedLaneScopes(cfg.ProjectRoot, cfg.EvolveDir, core.ResumeOptions{Log: stderr})
		if perr != nil {
			fmt.Fprintf(stderr, "[pool] WARN: the scan for paused lane cycles failed (%v); the plan keeps the triage order\n", perr)
		}
		now := time.Now()
		return pausedPlan{paused: paused, now: now, adoptable: inboxAdoptable(cfg.EvolveDir, laneForbidden(cfg.ProjectRoot, stderr)), itemFiles: inboxItemFiles(cfg.EvolveDir), warn: stderr,
			parkedResume: parkedLanes{cfg: cfg, warn: stderr, now: now, emit: pp.signals.Emit}.resume(ctx, paused)}.order(todos), err
	}
}
