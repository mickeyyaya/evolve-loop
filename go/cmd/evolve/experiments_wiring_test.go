package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/harnessversion"
	"github.com/mickeyyaya/evolve-loop/go/internal/hostpressure"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func callsInFunc(t *testing.T, file, fn string) map[string]bool {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]bool{}
	for _, decl := range parsed.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn {
			continue
		}
		ast.Inspect(fd, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok {
					calls[id.Name] = true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if pkg, ok := sel.X.(*ast.Ident); ok {
						calls[pkg.Name+"."+sel.Sel.Name] = true
					}
				}
			}
			return true
		})
	}
	return calls
}

func TestExperiments_AreWiredIntoTheCycleOrchestrator(t *testing.T) {
	t.Parallel()
	if !callsInFunc(t, "cmd_cycle.go", "wireOrchestratorDeps")["experimentStampOption"] {
		t.Fatal("wireOrchestratorDeps must call experimentStampOption: a cycle's run record carries its stamp only through it")
	}
	stamp := callsInFunc(t, "experiments_wiring.go", "experimentStampOption")
	if !stamp["experimentOptions"] {
		t.Fatal("experimentStampOption must call experimentOptions: a cycle's run record carries its arms and config_hash only through it")
	}
	if !stamp["productionStampSources"] {
		t.Fatal("experimentStampOption must pass productionStampSources: a cycle's run record carries its covariates and harness_version only through it")
	}
	if !callsInFunc(t, "experiments_wiring.go", "experimentOptions")["core.WithExperiments"] {
		t.Fatal("experimentOptions must pass core.WithExperiments")
	}
}

func TestExperimentOptions_AFallbackPolicyGetsNoOption(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "policy.json")
	if got := experimentOptions(policy.Policy{}, errors.New("load failed"), path, core.StampSources{}); len(got) != 0 {
		t.Fatalf("a failed load gave %d options, want none", len(got))
	}
	if got := experimentOptions(policy.Policy{}, nil, path, core.StampSources{}); len(got) != 1 {
		t.Fatalf("a loaded policy gave %d options, want 1", len(got))
	}
}

func TestExperimentStampOption_BuildsTheOptionOfTheProjectPolicy(t *testing.T) {
	t.Parallel()
	root, evolveDir := wiringRoot(t, "")
	resolve := func(cliroute.Request) (cliroute.Decision, error) { return cliroute.Decision{}, nil }
	if got := experimentStampOption(root, evolveDir, policy.Policy{}, nil, resolve); len(got) != 1 {
		t.Fatalf("a loaded policy gave %d options, want 1", len(got))
	}
	if got := experimentStampOption(root, evolveDir, policy.Policy{}, errors.New("load failed"), resolve); len(got) != 0 {
		t.Fatalf("a failed load gave %d options, want none", len(got))
	}
}

func fakeStampHost() stampHost {
	return stampHost{
		loadAverage: func() (float64, bool) { return 3.5, true },
		liveWidth:   func() (int, bool) { return 6, true },
		buildSeat:   func(int) (string, string, bool) { return "claude-tmux", "deep", true },
		servedModel: func(cli, tier string) (string, bool) { return cli + "/" + tier + "-served", true },
		cliVersion:  func(cli string) (string, bool) { return "2.3.16", true },
	}
}

func TestStampHost_CollectsEachCovariateOfTheCycle(t *testing.T) {
	t.Parallel()
	got := fakeStampHost().covariates(4)
	if got.LoadAvg1 == nil || *got.LoadAvg1 != 3.5 || got.LiveWidth == nil || *got.LiveWidth != 6 {
		t.Fatalf("load or width missing: %+v", got)
	}
	if got.CLIVersion != "2.3.16" || got.ServedModel != "claude-tmux/deep-served" {
		t.Fatalf("seat covariates wrong: %+v", got)
	}
	if got.SizeClass != "" {
		t.Fatalf("no size class exists before scout, got %q", got.SizeClass)
	}
}

func TestStampHost_UnknownValuesStayAbsent(t *testing.T) {
	t.Parallel()
	blind := fakeStampHost()
	blind.loadAverage = func() (float64, bool) { return 0, false }
	blind.liveWidth = func() (int, bool) { return 0, false }
	blind.cliVersion = func(string) (string, bool) { return "", false }
	blind.servedModel = func(string, string) (string, bool) { return "", false }
	if got := blind.covariates(1); got.LoadAvg1 != nil || got.LiveWidth != nil || got.CLIVersion != "" || got.ServedModel != "" {
		t.Fatalf("an unknown value was recorded: %+v", got)
	}
	seatless := fakeStampHost()
	seatless.buildSeat = func(int) (string, string, bool) { return "", "", false }
	got := seatless.covariates(1)
	if got.CLIVersion != "" || got.ServedModel != "" || got.LoadAvg1 == nil {
		t.Fatalf("with no routed seat only the host covariates remain: %+v", got)
	}
}

func TestLoadFromReader_AFailedReadIsAbsent(t *testing.T) {
	t.Parallel()
	if load, ok := loadFromReader(func() (hostpressure.Reading, error) { return hostpressure.Reading{Load1: 2.5}, nil }); !ok || load != 2.5 {
		t.Fatalf("got %v %v, want 2.5 true", load, ok)
	}
	if _, ok := loadFromReader(func() (hostpressure.Reading, error) {
		return hostpressure.Reading{Load1: 9}, errors.New("sysctl failed")
	}); ok {
		t.Fatal("a failed read must be absent")
	}
}

func TestBuildSeatOf_NamesTheBuildSeatOfTheCycle(t *testing.T) {
	t.Parallel()
	var seen cliroute.Request
	resolve := func(req cliroute.Request) (cliroute.Decision, error) {
		seen = req
		return cliroute.Decision{Plan: llmroute.Plan{Candidates: []string{"codex-tmux", "agy"}, Model: "balanced"}}, nil
	}
	cli, tier, ok := buildSeatOf(resolve, "/proj")(17)
	if !ok || cli != "codex-tmux" || tier != "balanced" {
		t.Fatalf("got %q %q %v", cli, tier, ok)
	}
	if seen.Agent != "build" || seen.Phase != "build" || seen.ProjectRoot != "/proj" || seen.Cycle != 17 {
		t.Fatalf("the request was %+v", seen)
	}
	failing := func(cliroute.Request) (cliroute.Decision, error) { return cliroute.Decision{}, errors.New("refused") }
	if _, _, ok := buildSeatOf(failing, "/proj")(1); ok {
		t.Fatal("a refused route must be absent")
	}
	empty := func(cliroute.Request) (cliroute.Decision, error) { return cliroute.Decision{}, nil }
	if _, _, ok := buildSeatOf(empty, "/proj")(1); ok {
		t.Fatal("a route with no candidate must be absent")
	}
}

func TestCLIVersionFrom_ReadsTheVersionOfTheBinaryOfTheSeat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	read := cliVersionFrom(dir)
	if _, ok := read("claude-tmux"); ok {
		t.Fatal("no cache file must be absent")
	}
	cache := filepath.Join(dir, looppreflight.VersionCacheFile)
	if err := os.WriteFile(cache, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := read("claude-tmux"); ok {
		t.Fatal("a malformed cache must be absent")
	}
	if err := os.WriteFile(cache, []byte(`{"claude":"2.3.16","codex":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := read("claude-tmux"); !ok || got != "2.3.16" {
		t.Fatalf("got %q %v, want 2.3.16 true", got, ok)
	}
	if _, ok := read("codex"); ok {
		t.Fatal("an empty version must be absent")
	}
	if _, ok := read("agy"); ok {
		t.Fatal("a binary with no entry must be absent")
	}
}

func commitJudgeRepo(t *testing.T, root string) {
	t.Helper()
	repo := gittest.At(t, root)
	repo.Write("go/internal/acssuite/runner.go", "package acssuite")
	repo.Git("add", "go")
	repo.Git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "judge")
}

func TestProductionStampSources_ReadTheProjectAndNeverTheEnvironment(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := lanebudget.WriteLiveWidth(filepath.Join(evolveDir, lanebudget.LiveWidthFile), os.Getpid(), 5); err != nil {
		t.Fatal(err)
	}
	resolve := func(cliroute.Request) (cliroute.Decision, error) {
		return cliroute.Decision{Plan: llmroute.Plan{Candidates: []string{"claude-tmux"}, Model: "deep"}}, nil
	}
	sources := productionStampSources(root, evolveDir, resolve)

	covariates := sources.Covariates(2)
	if covariates.LiveWidth == nil || *covariates.LiveWidth != 5 {
		t.Fatalf("the live width must come from the file of the evolve dir: %+v", covariates)
	}
	commitJudgeRepo(t, root)
	first, err := sources.HarnessVersion()
	if err != nil || len(first) != 64 {
		t.Fatalf("harness version = %q, %v", first, err)
	}
	if err := os.MkdirAll(filepath.Join(evolveDir, "build-explanation-contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(evolveDir, "build-explanation-contracts", "cycle-1.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if again, err := sources.HarnessVersion(); err != nil || again != first {
		t.Fatalf("a runtime snapshot moved the harness version: %q -> %q (%v)", first, again, err)
	}
	want, err := harnessversion.Of(root)
	if err != nil || first != want {
		t.Fatalf("harness version = %q, want %q (%v)", first, want, err)
	}
}

func frozenExperimentRoot(t *testing.T) (root, evolveDir string) {
	t.Helper()
	row := policy.Experiment{
		ID: "frozen-row", Class: "A", Design: policy.DesignConcurrent, Unit: "landing",
		Variants: []policy.ExperimentVariant{
			{Name: "control", Policy: map[string]any{"cover_changed.stage": "off"}},
			{Name: "treatment", Policy: map[string]any{"cover_changed.stage": "enforce"}},
		},
		Allocation: []int{50, 50},
		DeltaMin:   0.8,
		MaxN:       40,
	}
	root, evolveDir = wiringRoot(t, "")
	path := filepath.Join(evolveDir, "policy.json")
	write := func(r policy.Experiment) {
		raw, err := json.Marshal(policy.Policy{Experiments: []policy.Experiment{r}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(row)
	if err := policy.RegisterExperiments(path, []policy.Experiment{row}); err != nil {
		t.Fatal(err)
	}
	row.MaxN = 99
	write(row)
	return root, evolveDir
}

func TestWireOrchestratorDeps_AFrozenAnalysisFieldStopsTheCycleAndKeepsTheFreeze(t *testing.T) {
	root, evolveDir := frozenExperimentRoot(t)
	registry := filepath.Join(evolveDir, policy.ExperimentRegistryFile)
	before, err := os.ReadFile(registry)
	if err != nil {
		t.Fatal(err)
	}

	d := wireOrchestratorDeps(root, evolveDir, io.Discard, routingRun{})

	if !errors.Is(d.RoutingErr, policy.ErrAnalysisFrozen) || d.Orchestrator != nil {
		t.Fatalf("a changed analysis field must stop the cycle: err=%v orch=%v", d.RoutingErr, d.Orchestrator)
	}
	var frozen *policy.FrozenRowError
	if !errors.As(d.RoutingErr, &frozen) || frozen.ID != "frozen-row" {
		t.Fatalf("the refusal must carry the row: %v", d.RoutingErr)
	}
	after, err := os.ReadFile(registry)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the registry changed: %v", err)
	}
	if _, err := policy.Load(filepath.Join(evolveDir, "policy.json")); !errors.Is(err, policy.ErrAnalysisFrozen) {
		t.Fatalf("the next load must still refuse: %v", err)
	}
}

func TestWireOrchestratorDeps_AnUnreadableRegistryStopsTheCycle(t *testing.T) {
	root, evolveDir := frozenExperimentRoot(t)
	if err := os.WriteFile(filepath.Join(evolveDir, policy.ExperimentRegistryFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d := wireOrchestratorDeps(root, evolveDir, io.Discard, routingRun{}); !errors.Is(d.RoutingErr, policy.ErrExperimentRegistry) {
		t.Fatalf("got %v, want ErrExperimentRegistry", d.RoutingErr)
	}
}
