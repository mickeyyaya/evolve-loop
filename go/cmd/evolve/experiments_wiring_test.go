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
	if !callsInFunc(t, "cmd_cycle.go", "wireOrchestratorDeps")["experimentOptions"] {
		t.Fatal("wireOrchestratorDeps must call experimentOptions: a cycle's run record carries its arms and config_hash only through it")
	}
	if !callsInFunc(t, "experiments_wiring.go", "experimentOptions")["core.WithExperiments"] {
		t.Fatal("experimentOptions must pass core.WithExperiments")
	}
}

func TestExperimentOptions_AFallbackPolicyGetsNoOption(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "policy.json")
	if got := experimentOptions(policy.Policy{}, errors.New("load failed"), path); len(got) != 0 {
		t.Fatalf("a failed load gave %d options, want none", len(got))
	}
	if got := experimentOptions(policy.Policy{}, nil, path); len(got) != 1 {
		t.Fatalf("a loaded policy gave %d options, want 1", len(got))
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
