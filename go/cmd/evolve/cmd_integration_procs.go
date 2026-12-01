package main

import (
	"context"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/mickeyyaya/evolve-loop/go/internal/acsrunner"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/overlap"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type consoleTokens struct {
	cpus func() int

	mu       sync.Mutex
	lastWarn string
}

func (t *consoleTokens) hostCPUs() int {
	if t.cpus != nil {
		return t.cpus()
	}
	return runtime.NumCPU()
}

func (t *consoleTokens) warnOnce(line string, warn io.Writer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if line == "" || line == t.lastWarn {
		return
	}
	t.lastWarn = line
	_, _ = io.WriteString(warn, line)
}

func (t *consoleTokens) procs(projectRoot string, warn io.Writer) int {
	cpus := t.hostCPUs()
	gates := policy.LoadOrDefaults(filepath.Join(paths.EvolveDirOf(projectRoot), "policy.json"), io.Discard).GatesConfig()
	var line strings.Builder
	pool := lanebudget.Pool(gates.CPUTokenPool, cpus, &line)
	t.warnOnce(line.String(), warn)
	return lanebudget.ConsoleShare(pool, gates.CPUTokenConsole, cpus)
}

type procsReader func() int

func (e integrationEnv) consoleProcs(projectRoot string, warn io.Writer) procsReader {
	tokens := e.Tokens
	if tokens == nil {
		tokens = &consoleTokens{}
	}
	return func() int { return tokens.procs(projectRoot, warn) }
}

func (p procsReader) scope(ctx context.Context) context.Context {
	return lanebudget.WithProcs(ctx, p())
}

func (p procsReader) gate(gate integration.Gate) integration.Gate {
	return func(ctx context.Context, tip string, tier overlap.Tier) error {
		return gate(p.scope(ctx), tip, tier)
	}
}

func (p procsReader) packageTest(test integration.PackageTest) integration.PackageTest {
	return func(ctx context.Context, tip, pkg string) (integration.TestOutcome, error) {
		return test(p.scope(ctx), tip, pkg)
	}
}

func (p procsReader) predicates(run integration.PredicateRun) integration.PredicateRun {
	return func(ctx context.Context, tip string, cycle int) (acsrunner.Verdict, error) {
		return run(p.scope(ctx), tip, cycle)
	}
}

func (p procsReader) pack(steps []integration.PackStep) []integration.PackStep {
	scoped := make([]integration.PackStep, len(steps))
	for i, step := range steps {
		scoped[i] = integration.PackStep{Name: step.Name, Run: p.packageTest(step.Run)}
	}
	return scoped
}
