package gccmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/sessionreaper"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	exitOK      = 0
	exitFailed  = 1
	exitRefused = 3
	exitUsage   = 10

	orphanGCTimeout = sessionreaper.DefaultReapTimeout
	ghTimeout       = 30 * time.Second
)

type StaleLane struct {
	Leaf, Path, Branch string
	Cycle              int
	Keep               string
}

type PlanInputs struct {
	Policy   gc.Policy
	Channels []gcpolicy.ChannelRetention
}

func Block(pol policy.Policy) gc.Policy {
	if pol.GC == nil {
		return gc.Policy{}
	}
	return *pol.GC
}

func PlanInputsOf(pol policy.Policy) PlanInputs {
	return PlanInputs{Policy: Block(pol), Channels: pol.EventsConfig().GCChannels()}
}

type Deps struct {
	PrintVerbJSON        func(verb string, v any, stdout, stderr io.Writer) int
	RootWarner           func(verb string, stderr io.Writer) func(string)
	Getwd                func() (string, error)
	PlanRunDirGC         func(evolveDir string, in PlanInputs, discoverFailed func(error)) (gc.Manifest, error)
	WorktreeGCOptions    func(projectRoot, evolveDir string, pol gc.WorktreesPolicy, log io.Writer) gc.WorktreeOptions
	DevWorktreeGCOptions func(projectRoot, evolveDir string, pol gc.Policy) (gc.DevOptions, error)
	LastCycleNumber      func(ctx context.Context, st core.Storage) (int, error)
	PlanStaleLanes       func(ctx context.Context, projectRoot, base string, now time.Time) ([]StaleLane, error)
	RemoveStaleLane      func(ctx context.Context, projectRoot string, l StaleLane, stdout, stderr io.Writer) bool
	Exec                 sysexec.RunFunc
	TempRoot             string
}

func (d Deps) exec() sysexec.RunFunc {
	if d.Exec != nil {
		return d.Exec
	}
	return sysexec.DefaultRunner
}

func (d Deps) getwd() (string, error) {
	if fn := d.Getwd; fn != nil {
		return fn()
	}
	return os.Getwd()
}

func (d Deps) printVerbJSON(verb string, v any, stdout, stderr io.Writer) int {
	if fn := d.PrintVerbJSON; fn != nil {
		return fn(verb, v, stdout, stderr)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "evolve %s: encode the JSON result: %v\n", verb, err)
		return exitFailed
	}
	return exitOK
}

func (d Deps) rootWarner(verb string, stderr io.Writer) func(string) {
	if fn := d.RootWarner; fn != nil {
		return fn(verb, stderr)
	}
	return func(m string) { fmt.Fprintf(stderr, "%s: WARN: %s\n", verb, m) }
}

func (d Deps) planRunDirGC(evolveDir string, in PlanInputs, discoverFailed func(error)) (gc.Manifest, error) {
	if fn := d.PlanRunDirGC; fn != nil {
		return fn(evolveDir, in, discoverFailed)
	}
	return gc.Manifest{}, errors.New("PlanRunDirGC dependency is not wired")
}

func (d Deps) worktreeGCOptions(projectRoot, evolveDir string, pol gc.WorktreesPolicy, log io.Writer) gc.WorktreeOptions {
	if fn := d.WorktreeGCOptions; fn != nil {
		return fn(projectRoot, evolveDir, pol, log)
	}
	return gc.WorktreeOptions{ProjectRoot: projectRoot, EvolveDir: evolveDir, Policy: pol, Log: log}
}

func (d Deps) devWorktreeGCOptions(projectRoot, evolveDir string, pol gc.Policy) (gc.DevOptions, error) {
	if fn := d.DevWorktreeGCOptions; fn != nil {
		return fn(projectRoot, evolveDir, pol)
	}
	return gc.DevOptions{}, errors.New("DevWorktreeGCOptions dependency is not wired")
}

func (d Deps) lastCycleNumber(ctx context.Context, st core.Storage) (int, error) {
	if fn := d.LastCycleNumber; fn != nil {
		return fn(ctx, st)
	}
	return 0, errors.New("LastCycleNumber dependency is not wired")
}

func (d Deps) planStaleLanes(ctx context.Context, projectRoot, base string, now time.Time) ([]StaleLane, error) {
	if fn := d.PlanStaleLanes; fn != nil {
		return fn(ctx, projectRoot, base, now)
	}
	return nil, errors.New("PlanStaleLanes dependency is not wired")
}

func (d Deps) removeStaleLane(ctx context.Context, projectRoot string, l StaleLane, stdout, stderr io.Writer) bool {
	if fn := d.RemoveStaleLane; fn != nil {
		return fn(ctx, projectRoot, l, stdout, stderr)
	}
	return true
}

func (d Deps) absoluteRoot(projectRoot string, stderr io.Writer) string {
	return paths.AbsoluteRoot("--project-root", projectRoot, d.rootWarner("evolve gc", stderr))
}
