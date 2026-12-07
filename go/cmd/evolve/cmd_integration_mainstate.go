package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	integrationVerifyUsage = "usage: evolve integration verify [--tip SHA] [--project-root P]"
	mainStateLock          = "main-state"
	mainStateOrigin        = "evolve.integrationMainState"
)

var errMainStateNotLocal = errors.New("the local floor does not decide the stop")

func (e integrationEnv) mainState(ctx context.Context, plane, commit string, warn io.Writer) error {
	evolveDir := paths.EvolveDirOf(plane)
	return flock.WithPathLock(filepath.Join(evolveDir, mainStateLock), func() error {
		return e.mainStateLocked(ctx, plane, commit, warn)
	})
}

func (e integrationEnv) mainStateLocked(ctx context.Context, plane, commit string, warn io.Writer) error {
	main, err := mainsource.Resolve(ctx, plane)
	if err != nil {
		return fmt.Errorf("main state: read the main source: %w", err)
	}
	if main.Source != policy.MainSourceLocal {
		return fmt.Errorf("main state: integration.main_source is %s: %w", main.Source, errMainStateNotLocal)
	}
	repo := integration.Repo{Dir: plane, Git: e.Git}
	head, err := integration.LocalMain{Repo: repo}.Head(ctx)
	if err != nil {
		return fmt.Errorf("main state: read the head: %w", err)
	}
	if head != commit {
		return nil
	}
	rec, coverage, err := e.localCI(repo, plane, warn).Read(head)
	if err != nil {
		return fmt.Errorf("main state: %w", err)
	}
	if coverage != integration.Covers {
		return fmt.Errorf("main state: the verdict record of %s does not cover the pack", head)
	}
	if rec.Verdict == integration.Red {
		return e.openFloorStop(plane, rec, warn)
	}
	return e.releaseOnGreen(ctx, plane, rec, warn)
}

func (e integrationEnv) openFloorStop(plane string, rec integration.VerdictRecord, warn io.Writer) error {
	opened, err := core.OpenMainFloorRedStop(plane, rec)
	if opened {
		e.Emit(plane, warn, core.FloorRedIncident(rec, mainStateOrigin, err))
	}
	if err != nil {
		return fmt.Errorf("main state: %w", err)
	}
	return nil
}

func (e integrationEnv) releaseOnGreen(ctx context.Context, plane string, rec integration.VerdictRecord, warn io.Writer) error {
	evolveDir := paths.EvolveDirOf(plane)
	stop, holds := selfheal.ReadStop(evolveDir, warn)
	if !holds {
		return nil
	}
	release := slices.DeleteFunc(core.StopUnprovableKeys(stop), core.IsCIKey)
	proven, runErr := e.packageKeysGreenAt(ctx, plane, rec.Commit, stop, warn)
	release = append(release, proven...)
	emit := func(ev signalcenter.Event) { e.Emit(plane, warn, ev) }
	stopRelease := selfheal.StopRelease{
		EvolveDir: evolveDir, Now: e.Now, Emit: emit,
		Event:   signalcenter.Event{Origin: mainStateOrigin},
		Consume: fixItemCloser(plane, warn),
	}
	if err := retireOriginKeys(stopRelease, warn, "local floor green at "+rec.Commit); err != nil {
		return fmt.Errorf("main state: retire the origin keys of the stop: %w", err)
	}
	if err := stopRelease.Keys(release, "local floor green at "+rec.Commit); err != nil {
		return fmt.Errorf("main state: release the stop: %w", err)
	}
	if runErr != nil {
		return fmt.Errorf("main state: the package keys of the stop could not be run at %s, so none is released: %w", rec.Commit, runErr)
	}
	return nil
}

func (e integrationEnv) packageKeysGreenAt(ctx context.Context, plane, head string, stop mainstop.Stop, warn io.Writer) ([]baseattr.Key, error) {
	if len(core.StopUnprovableKeys(stop)) == len(stop.Keys) {
		return nil, nil
	}
	procs := e.consoleProcs(plane, warn)
	run := core.UnprovableKeysStayRed(func(ctx context.Context, rev string, reds baseattr.Reds) ([]baseattr.Key, error) {
		return e.KeyRun(plane, warn)(procs.scope(ctx), rev, reds)
	})
	red, err := run(ctx, head, mainstop.ProofReds(stop.Keys))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(mainstop.Without(stop.Keys, red), core.IsUnprovableKey), nil
}
