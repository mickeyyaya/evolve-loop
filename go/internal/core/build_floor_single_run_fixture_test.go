package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type floorSpec struct {
	policy        string
	base, changed map[string]string
	plainRed      map[string]int
	coverRed      map[string]int
	coverPlumbing bool
}

type floorRuns struct {
	mu       sync.Mutex
	spec     floorSpec
	plain    []string
	cover    []string
	args     [][]string
	profiles []string
	plainHit map[string]int
	coverHit map[string]int
}

func redOutput(pkg, test string) string {
	return fmt.Sprintf("=== RUN   %s\n--- FAIL: %s (0.01s)\nFAIL\texample.com/m/%s\t0.2s\nFAIL\n", test, test, strings.TrimPrefix(pkg, "./"))
}

func (r *floorRuns) plainRun(_ context.Context, _, pkg string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plain = append(r.plain, pkg)
	r.plainHit[pkg]++
	if r.plainHit[pkg] <= r.spec.plainRed[pkg] {
		return redOutput(pkg, "TestP"), false
	}
	return "ok\t" + pkg + "\n", true
}

func (r *floorRuns) coverRun(_ context.Context, _ int, _ string, profile string, args, tags []string) (string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cover = append(r.cover, strings.Join(args, ",")+"|"+strings.Join(tags, ","))
	r.args = append(r.args, slices.Clone(args))
	r.profiles = append(r.profiles, profile)
	if r.spec.coverPlumbing {
		return "no profile", coverStatusPlumbingError
	}
	for _, pkg := range args {
		r.coverHit[pkg]++
		if r.coverHit[pkg] <= r.spec.coverRed[pkg] {
			return redOutput(pkg, "TestP"), coverStatusTestsFailed
		}
	}
	if err := os.WriteFile(profile, []byte("mode: atomic\n"), 0o644); err != nil {
		return err.Error(), coverStatusPlumbingError
	}
	return "", coverStatusOK
}

func (r *floorRuns) plainCount(pkg string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, p := range r.plain {
		if p == pkg {
			n++
		}
	}
	return n
}

func (r *floorRuns) runsOf(pkg string) int {
	r.mu.Lock()
	n := 0
	for _, args := range r.args {
		if slices.Contains(args, pkg) {
			n++
		}
	}
	r.mu.Unlock()
	return n + r.plainCount(pkg)
}

func (r *floorRuns) coverCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.cover)
}

func newFloorRuns(t *testing.T, spec floorSpec) (ReviewInput, *floorRuns, *signalcenter.Center) {
	t.Helper()
	repo, baseSHA := auditRepo(t, spec.base)
	for name, body := range spec.changed {
		writeFile(t, filepath.Join(repo.Dir, name), body)
	}
	runs := &floorRuns{spec: spec, plainHit: map[string]int{}, coverHit: map[string]int{}}
	prevPlain, prevCover := buildSelfCheckRunner, coverPass
	buildSelfCheckRunner, coverPass = runs.plainRun, runs.coverRun
	t.Cleanup(func() { buildSelfCheckRunner, coverPass = prevPlain, prevCover })
	signals := signalcenter.New()
	in := ReviewInput{
		Phase: string(PhaseBuild), Worktree: repo.Dir, ProjectRoot: floorRoot(t, spec.policy), WorktreeBaseSHA: baseSHA,
		Signals: signals, Stderr: &strings.Builder{},
		baseRun: func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error) { return nil, nil },
	}
	return in, runs, signals
}

func coverFailures(ctx context.Context, in ReviewInput, paths []string) []string {
	failures, run := coverChangedFailures(ctx, in, paths)
	run.release()
	return failures
}
