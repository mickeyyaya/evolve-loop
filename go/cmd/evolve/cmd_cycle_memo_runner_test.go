package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func repoRootForMemoRunnerTest(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed; cannot locate repo root")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..")
	overlay := filepath.Join(root, ".evolve", "phases", "memo", "phase.json")
	if _, err := os.Stat(overlay); err != nil {
		t.Skipf("real memo overlay fixture not found at %s: %v", overlay, err)
	}
	registry := filepath.Join(root, "docs", "architecture", "phase-registry.json")
	if _, err := os.Stat(registry); err != nil {
		t.Skipf("built-in phase registry not found at %s: %v", registry, err)
	}
	isolated := t.TempDir()
	for _, rel := range []string{filepath.Join(".evolve", "phases", "memo", "phase.json"), filepath.Join("docs", "architecture", "phase-registry.json")} {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(isolated, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return isolated
}

func TestWireOrchestrator_MemoRunnerRegistered(t *testing.T) {
	root := repoRootForMemoRunnerTest(t)
	evolveDir := t.TempDir()

	d := wireOrchestratorDeps(root, evolveDir, io.Discard, routingRun{})
	if !d.Orchestrator.HasRunner(core.Phase("memo")) {
		t.Fatal(`RED (cycle-563): wireOrchestratorDeps did not register a PhaseRunner for "memo" even though the built-in registry marks it optional:true and the real .evolve/phases/memo/phase.json overlay activates it — the runner-registration loop's phasespec.ValidateUserSpec(s) call (cmd_cycle.go:406) rejects the single-word name that phasespec.ValidateUserSpecWithCatalog (used three lines above, cmd_cycle.go:399, for routing) correctly exempts. The router plans memo but nothing ever launches it.`)
	}
}
