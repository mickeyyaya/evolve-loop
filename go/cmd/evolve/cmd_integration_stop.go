package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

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

type mainCIReader func(ctx context.Context, projectRoot, sha string) (red bool, failed []string, err error)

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
			w.releaseJobKeysOnGreen(ctx, main)
			green, err := hold.Admit(ctx, main, tip)
			return w.landed(green, tip), err
		},
	}
}

func (w stopWiring) emit(e signalcenter.Event) {
	w.env.Emit(w.projectRoot, w.warn, e)
}

func (w stopWiring) hold() *selfheal.StopHold {
	evolveDir := paths.EvolveDirOf(w.projectRoot)
	gates := policy.LoadOrDefaults(filepath.Join(evolveDir, "policy.json"), w.warn).GatesConfig()
	return &selfheal.StopHold{
		EvolveDir: evolveDir, Enforced: gates.MainRedStopEnforced(), Warn: w.warn, Emit: w.emit,
		Event: signalcenter.Event{Origin: batchEventOrigin},
		Run: selfheal.KeyRun(core.CIKeysStayRed(func(ctx context.Context, rev string, reds baseattr.Reds) ([]baseattr.Key, error) {
			return w.env.KeyRun(w.projectRoot, w.warn)(ctx, rev, reds)
		})),
	}
}

func (w stopWiring) releaseJobKeysOnGreen(ctx context.Context, main string) {
	if w.env.MainCI == nil || !w.holdsJobKeys() {
		return
	}
	red, _, err := w.env.MainCI(ctx, w.projectRoot, main)
	if err != nil {
		fmt.Fprintf(w.warn, "[integration] WARN main-red stop: main CI of %s could not be read (%v), so no job key is released\n", main, err)
		return
	}
	if red {
		return
	}
	if err := w.release().OnMainGreen(main); err != nil {
		fmt.Fprintf(w.warn, "[integration] WARN main-red stop release: %v\n", err)
	}
}

func (w stopWiring) holdsJobKeys() bool {
	keys, err := w.release().HeldCIKeys()
	return err == nil && len(keys) > 0
}

func (w stopWiring) release() selfheal.StopRelease {
	return selfheal.StopRelease{
		EvolveDir: paths.EvolveDirOf(w.projectRoot), Now: w.env.Now, Emit: w.emit,
		Event:   signalcenter.Event{Origin: batchEventOrigin},
		Consume: fixItemCloser(w.projectRoot, w.warn),
	}
}

func (w stopWiring) landed(green []baseattr.Key, tip string) func() {
	release := w.release()
	return func() {
		if err := release.Keys(green, "batch main "+tip); err != nil {
			fmt.Fprintf(w.warn, "[integration] WARN main-red stop release: %v\n", err)
		}
	}
}
