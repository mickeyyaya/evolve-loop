package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
)

func TestRunRunDirGC_ADiscoveryOrPlanFailureIsAWarning(t *testing.T) {
	t.Parallel()
	evolveDir := filepath.Join(t.TempDir(), ".evolve")
	writeBoundaryFile(t, filepath.Join(evolveDir, "runs"), "")
	workspace := t.TempDir()
	var stderr bytes.Buffer

	runRunDirGC(loopConfig{EvolveDir: evolveDir}, workspace, "shadow", gcPlanInputs{}, &stderr)
	if !strings.Contains(stderr.String(), "[gc] WARN: discover failed: gc: read runs dir") || !strings.Contains(stderr.String(), "[gc] shadow: 0 items") {
		t.Errorf("stderr=%q, want the discover WARN and an empty shadow manifest", stderr.String())
	}
	stderr.Reset()
	runRunDirGC(loopConfig{EvolveDir: "relative/.evolve"}, workspace, "enforce", gcPlanInputs{}, &stderr)
	if !strings.Contains(stderr.String(), "[gc] WARN: plan failed: gc: EvolveDir must be absolute") || strings.Contains(stderr.String(), "enforce: applied") {
		t.Errorf("stderr=%q, want the plan WARN and nothing applied", stderr.String())
	}
}

func TestDispatchLogTTLDays_AnUnparseablePolicyUsesTheDefaultCatalog(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeBoundaryFile(t, filepath.Join(root, ".evolve", "policy.json"), "{")
	var stderr bytes.Buffer

	got := dispatchLogTTLDays(root, &stderr)

	if got != 30 || !strings.Contains(stderr.String(), "[prune-ephemeral] WARN: policy load failed:") {
		t.Errorf("dispatchLogTTLDays = %d, stderr=%q, want 30 and the WARN", got, stderr.String())
	}
}

func TestRunRunDirGC_AFailedEnforceApplyIsAWarning(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root removes from a read-only directory")
	}
	projectRoot := t.TempDir()
	dirs := gctest.AgedRunDirs(t, projectRoot, 12)
	var pol gc.Policy
	if err := json.Unmarshal([]byte(`{"runs":{"delete_after_days":14}}`), &pol); err != nil {
		t.Fatal(err)
	}
	runsDir := filepath.Dir(dirs[0])
	if err := os.Chmod(runsDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(runsDir, 0o755) })
	var stderr bytes.Buffer

	runRunDirGC(loopConfig{EvolveDir: filepath.Join(projectRoot, ".evolve")}, t.TempDir(), "enforce", gcPlanInputs{Policy: pol}, &stderr)

	if !strings.Contains(stderr.String(), "[gc] WARN: enforce apply failed:") || strings.Contains(stderr.String(), "[gc] enforce: applied") {
		t.Errorf("stderr=%q, want the apply WARN and no applied line", stderr.String())
	}
	for _, d := range dirs {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s is gone after a failed apply: %v", d, err)
		}
	}
}
