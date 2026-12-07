package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	roleIntegration  = "integration"
	batchEventOrigin = "evolve.integrationBatch"
)

type stopKeyRun func(projectRoot string, warn io.Writer) selfheal.KeyRun

type stopEmit func(projectRoot string, console io.Writer, e signalcenter.Event)

func attributedKeyRun(run baseattr.Runner) stopKeyRun {
	return func(projectRoot string, warn io.Writer) selfheal.KeyRun {
		return core.BaseRedAttributor(projectRoot, run, warn).RunAt
	}
}

func emitIntegrationSignalWithAttach(projectRoot string, console io.Writer, e signalcenter.Event, attach rootEventsAttacher) {
	signals, closeSignals := newRoleSignalCenterWithAttach(roleIntegration, projectRoot, paths.EvolveDirOf(projectRoot), console, attach)
	defer closeSignals()
	signals.Emit(e)
}

func emitIntegrationSignal(projectRoot string, console io.Writer, e signalcenter.Event) {
	emitIntegrationSignalWithAttach(projectRoot, console, e, nil)
}

func (e integrationEnv) projectRoot(op, flag string, stderr io.Writer) (string, int) {
	root := paths.AbsoluteRoot("--project-root", chooseRoot(flag, e.ProjectRootEnv, e.Root), nil)
	return root, checkRootDir(op, root, stderr)
}

type stopWiring struct {
	env         integrationEnv
	projectRoot string
	warn        io.Writer
}

func (e integrationEnv) stopGate(projectRoot string, warn io.Writer) integration.StopGate {
	w := stopWiring{env: e, projectRoot: projectRoot, warn: warn}
	hold := w.hold()
	return integration.StopGate{
		Red: func(pr integration.PR) error {
			return hold.Red(fmt.Sprintf("batch pull request %d", pr.Number))
		},
		Admit: func(ctx context.Context, main, tip string) (func(), error) {
			green, err := hold.Admit(ctx, main, tip)
			return w.landed(green, tip), err
		},
	}
}

func (w stopWiring) emit(e signalcenter.Event) {
	w.env.Emit(w.projectRoot, w.warn, e)
}

func (w stopWiring) hold() retiringHold {
	evolveDir := paths.EvolveDirOf(w.projectRoot)
	gates := policy.LoadOrDefaults(filepath.Join(evolveDir, "policy.json"), w.warn).GatesConfig()
	procs := w.env.consoleProcs(w.projectRoot, w.warn)
	hold := &selfheal.StopHold{
		EvolveDir: evolveDir, Enforced: gates.MainRedStopEnforced(), Warn: w.warn, Emit: w.emit,
		Event: signalcenter.Event{Origin: batchEventOrigin},
		Run: w.provenByTipRecord(selfheal.KeyRun(core.UnprovableKeysStayRed(func(ctx context.Context, rev string, reds baseattr.Reds) ([]baseattr.Key, error) {
			return w.env.KeyRun(w.projectRoot, w.warn)(procs.scope(ctx), rev, reds)
		}))),
	}
	return retiringHold{StopHold: hold, wiring: w}
}

func (w stopWiring) sourceIsLocal() bool {
	source, err := mainSourceOf(w.projectRoot)
	return err == nil && source == policy.MainSourceLocal
}

func (w stopWiring) release() selfheal.StopRelease {
	return selfheal.StopRelease{
		EvolveDir: paths.EvolveDirOf(w.projectRoot), Now: w.env.Now, Emit: w.emit,
		Event:   signalcenter.Event{Origin: batchEventOrigin},
		Consume: fixItemCloser(w.projectRoot, w.warn),
	}
}

func (w stopWiring) provenByTipRecord(run selfheal.KeyRun) selfheal.KeyRun {
	return func(ctx context.Context, rev string, reds baseattr.Reds) ([]baseattr.Key, error) {
		red, err := run(ctx, rev, reds)
		if err != nil || !w.tipFloorGreen(rev) {
			return red, err
		}
		return slices.DeleteFunc(slices.Clone(red), core.IsUnprovableKey), nil
	}
}

func (w stopWiring) tipFloorGreen(tip string) bool {
	source, err := mainSourceOf(w.projectRoot)
	if err != nil {
		fmt.Fprintf(w.warn, "integration batch: the tip record of %s proves no key: %v\n", tip, err)
		return false
	}
	if source != policy.MainSourceLocal {
		return false
	}
	verdict, err := w.env.peekMainCI(w.projectRoot, source).Watch(context.Background(), integration.PR{Tip: tip})
	if err != nil && !errors.Is(err, integration.ErrRunPending) {
		fmt.Fprintf(w.warn, "integration batch: the tip record of %s proves no key: %v\n", tip, err)
	}
	return err == nil && verdict == integration.Green
}

func (w stopWiring) landed(green []baseattr.Key, tip string) func() {
	release := w.release()
	return func() {
		if err := release.Keys(green, "batch main "+tip); err != nil {
			fmt.Fprintf(w.warn, "[integration] WARN main-red stop release: %v\n", err)
		}
	}
}
