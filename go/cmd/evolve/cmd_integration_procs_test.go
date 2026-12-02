package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/overlap"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
)

func fixedCPUs(n int) *consoleTokens {
	return &consoleTokens{cpus: func() int { return n }}
}

type kRecorder struct {
	mu sync.Mutex
	ks []int
}

func (r *kRecorder) run(ctx context.Context, _ string, _ ...string) (string, int, error) {
	k, _ := lanebudget.ProcsOf(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ks = append(r.ks, k)
	return "", 0, nil
}

func (r *kRecorder) seen() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.ks)
}

func procsFixture(t *testing.T, packageBody, predicateBody string) (integration.Repo, string) {
	t.Helper()
	g := gittest.Fixture(t)
	g.Write("go/go.mod", "module fixture\n\ngo 1.23\n")
	g.Write("go/p/p.go", "package p\n")
	g.Write("go/p/p_test.go", "package p\n\nimport (\n\t\"runtime\"\n\t\"testing\"\n)\n\nfunc TestA(t *testing.T) {\n"+packageBody+"\n}\n\nvar _ = runtime.GOMAXPROCS\n")
	g.Write("go/acs/cycle9/predicates_test.go", "package cycle9\n\nimport (\n\t\"runtime\"\n\t\"testing\"\n)\n\nfunc TestC9_001(t *testing.T) {\n"+predicateBody+"\n}\n\nvar _ = runtime.GOMAXPROCS\n")
	g.Git("add", "-A")
	g.Git("commit", "-q", "-m", "fixture")
	return integration.Repo{Dir: g.Dir, Git: integration.SysGit()}, strings.TrimSpace(g.Git("rev-parse", "HEAD"))
}

func TestSysL2Command_RefusesToStartAProcessWhenTheContextHoldsNoK(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out, code, err := sysL2Command(context.Background(), dir, "sh", "-c", "touch started")
	if !errors.Is(err, errL2NoProcs) || code != -1 || out != "" {
		t.Errorf("sysL2Command with no k = %q, %d, %v, want the no-k refusal", out, code, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "started")); statErr == nil {
		t.Error("the command started with no k in its context")
	}
}

func TestSysL2Command_TheChildGetsGOMAXPROCSOfK(t *testing.T) {
	t.Parallel()
	out, code, err := sysL2Command(lanebudget.WithProcs(context.Background(), 5), t.TempDir(), "sh", "-c", "echo $GOMAXPROCS")
	if err != nil || code != 0 || strings.TrimSpace(out) != "5" {
		t.Errorf("sysL2Command = %q, %d, %v, want GOMAXPROCS 5", out, code, err)
	}
}

func TestL2CommandArgv_OnlyAGoTestArgvGetsPAndParallelOfK(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		argv, want []string
	}{
		{"a go test", []string{"go", "test", "-count=1", "./p"}, []string{"go", "test", "-p", "6", "-parallel", "6", "-count=1", "./p"}},
		{"a go build", []string{"go", "build", "./..."}, []string{"go", "build", "./..."}},
		{"a make target", []string{"make", "test-integration"}, []string{"make", "test-integration"}},
	}
	for _, c := range cases {
		if got := l2CommandArgv(6, c.argv); !slices.Equal(got, c.want) {
			t.Errorf("%s: l2CommandArgv = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBatchTest_EachGoTestOfTheFloorStartsAtTheConsoleK(t *testing.T) {
	t.Parallel()
	repo, tip := procsFixture(t,
		"\tif got := runtime.GOMAXPROCS(0); got != 6 {\n\t\tt.Fatalf(\"GOMAXPROCS = %d, want 6\", got)\n\t}",
		"\tif got := runtime.GOMAXPROCS(0); got != 6 {\n\t\tt.Fatalf(\"GOMAXPROCS = %d, want 6\", got)\n\t}")
	env := integrationEnv{Run: sysL2Command, Git: integration.SysGit(), Tokens: fixedCPUs(14)}
	bt := env.batchTest(repo, repo.Dir, io.Discard)

	out, err := bt.Test(context.Background(), tip, "./p")
	if err != nil || !out.Green {
		t.Errorf("the package test = %+v, %v, want green under GOMAXPROCS 6: %s", out, err, out.Output)
	}
	verdict, err := bt.Predicates(context.Background(), tip, 9)
	if err != nil || verdict.RedCount != 0 || len(verdict.Predicates) == 0 {
		t.Errorf("the predicates = %+v, %v, want one green predicate run at GOMAXPROCS 6", verdict, err)
	}
}

func TestBatchTest_TheGateAndEachPackStepGetTheConsoleKAndThePackRecordsIt(t *testing.T) {
	t.Parallel()
	repo, tip := procsFixture(t, "", "")
	rec := &kRecorder{}
	env := integrationEnv{Run: rec.run, Git: integration.SysGit(), Tokens: fixedCPUs(14)}
	bt := env.batchTest(repo, repo.Dir, io.Discard)

	if err := bt.Composer.Gate(context.Background(), tip, overlap.T3); err != nil {
		t.Fatal(err)
	}
	if got := rec.seen(); !slices.Equal(got, []int{6, 6}) {
		t.Errorf("the build and vet of the gate ran at k %v, want 6 and 6", got)
	}
	for _, step := range bt.Pack {
		out, err := step.Run(context.Background(), tip, step.Name)
		if err != nil || !out.Green || out.Tokens != 6 {
			t.Errorf("pack step %s = %+v, %v, want green with Tokens 6", step.Name, out, err)
		}
	}
	if got := rec.seen(); len(got) != 8 || slices.Contains(got, 0) {
		t.Errorf("the gate and the six pack steps ran at k %v, want eight runs and no run with no k", got)
	}
}

func TestLocalCI_TheRerunAndTheLocalFloorRunEachTierAtTheConsoleK(t *testing.T) {
	t.Parallel()
	repo, tip := procsFixture(t, "", "")
	rec := &kRecorder{}
	env := integrationEnv{Run: rec.run, Git: integration.SysGit(), Tokens: fixedCPUs(14)}
	ci := env.localCI(repo, repo.Dir, io.Discard)

	if _, err := ci.Watch(context.Background(), integration.PR{Tip: tip}); err != nil {
		t.Fatal(err)
	}
	stored, coverage, err := ci.Read(tip)
	if err != nil || coverage != integration.Covers || len(stored.Tiers) != 7 || stored.Tiers[6].Name != "acs-durable" {
		t.Fatalf("record = %+v, %v, %v, want seven tiers, the acs-durable tier last", stored, coverage, err)
	}
	for _, tier := range stored.Tiers {
		if tier.Tokens != 6 {
			t.Errorf("tier %s kept tokens %d, want 6", tier.Name, tier.Tokens)
		}
	}
}

func TestBatchTest_APoolChangeBetweenTwoGateCallsMovesK(t *testing.T) {
	t.Parallel()
	repo, tip := procsFixture(t, "", "")
	rec := &kRecorder{}
	env := integrationEnv{Run: rec.run, Git: integration.SysGit(), Tokens: fixedCPUs(14)}
	gate := env.batchTest(repo, repo.Dir, io.Discard).Composer.Gate
	steps := []struct{ policy string }{{`{"gates":{"cpu_token_pool":12}}`}, {`{"gates":{"cpu_token_pool":8}}`}, {`{"gates":{"cpu_token_pool":12,"cpu_token_console":14}}`}}
	var got []int
	for _, step := range steps {
		writeL2Policy(t, repo.Dir, step.policy)
		before := len(rec.seen())
		if err := gate(context.Background(), tip, overlap.T1); err != nil {
			t.Fatal(err)
		}
		got = append(got, rec.seen()[before:]...)
	}
	if !slices.Equal(got, []int{6, 4, 14}) {
		t.Errorf("the gate ran at k %v, want 6 for pool 12, 4 for pool 8 and 14 for the rollback value", got)
	}
}

func TestBatchTest_AClampedPoolWarnsOncePerBatchNotOncePerCommand(t *testing.T) {
	t.Parallel()
	repo, tip := procsFixture(t, "", "")
	rec := &kRecorder{}
	env := integrationEnv{Run: rec.run, Git: integration.SysGit(), Tokens: fixedCPUs(4)}
	writeL2Policy(t, repo.Dir, `{"gates":{"cpu_token_pool":64}}`)
	var warn strings.Builder
	bt := env.batchTest(repo, repo.Dir, &warn)

	for range 3 {
		if err := bt.Composer.Gate(context.Background(), tip, overlap.T3); err != nil {
			t.Fatal(err)
		}
	}
	if got := rec.seen(); len(got) != 6 || slices.Contains(got, 0) || got[0] != 2 {
		t.Errorf("the gate ran at k %v, want six runs at k 2 for a pool clamped to 4", got)
	}
	if lines := strings.Count(warn.String(), "cpu_token_pool"); lines != 1 {
		t.Errorf("the clamp warning was written %d times, want once: %q", lines, warn.String())
	}
}

func TestStopWiring_TheBatchKeyRunNeverGetsAFloorKeyAndLeavesItRed(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	var ran []baseattr.Key
	s.env.KeyRun = func(string, io.Writer) selfheal.KeyRun {
		return func(_ context.Context, _ string, reds baseattr.Reds) ([]baseattr.Key, error) {
			ran = append(ran, reds.Keys...)
			return nil, nil
		}
	}
	hold := stopWiring{env: s.env, projectRoot: s.root, warn: io.Discard}.hold()
	floor := baseattr.Key{Package: core.FloorPackage, Test: "vet"}

	red, err := hold.Run(context.Background(), "rev", mainstop.ProofReds([]baseattr.Key{stopJourneyKey, floor}))

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ran, []baseattr.Key{stopJourneyKey}) || !slices.Contains(red, floor) {
		t.Errorf("run got %v and red = %v; want the run to get only the package key and the floor key to stay red", ran, red)
	}
}

func TestStopWiring_TheBaseRedAttributionRunsAtTheConsoleK(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.env.Tokens = fixedCPUs(14)
	var seen []int
	s.env.KeyRun = func(string, io.Writer) selfheal.KeyRun {
		return func(ctx context.Context, _ string, _ baseattr.Reds) ([]baseattr.Key, error) {
			k, _ := lanebudget.ProcsOf(ctx)
			seen = append(seen, k)
			return nil, nil
		}
	}
	hold := stopWiring{env: s.env, projectRoot: s.root, warn: io.Discard}.hold()

	if _, err := hold.Run(context.Background(), "rev", mainstop.ProofReds([]baseattr.Key{stopJourneyKey})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []int{6}) {
		t.Errorf("the key run saw k %v, want 6", seen)
	}
}
