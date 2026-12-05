package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func seatACSRun(t *testing.T) (workspace string, claims map[signalcenter.Code]signalcenter.Event) {
	t.Helper()
	root, project := t.TempDir(), t.TempDir()
	pkgDir := filepath.Join(root, "go", "acs", "cycle7")
	workspace = filepath.Join(project, ".evolve", "runs", "cycle-7")
	for _, dir := range []string{pkgDir, workspace} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(root, "go", "go.mod"):          "module example.com/acsfixture\n\ngo 1.21\n",
		filepath.Join(pkgDir, "predicates_test.go"):  "//go:build acs\n\npackage cycle7\n\nimport \"testing\"\n\nfunc TestC7_001_Green(t *testing.T) {}\n",
		filepath.Join(workspace, "cycle-state.json"): "{}\n",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	code, stdout, stderr := runACSSuiteCLI(t, "--cycle", "7", "--root", root, "--evolve-dir", filepath.Join(project, ".evolve"))

	if code != 0 {
		t.Fatalf("exit = %d, want 0: a claim signal must not change the verdict (stdout=%q stderr=%q)", code, stdout, stderr)
	}
	chunk, err := signalcenter.ReadStream(filepath.Join(workspace, signalcenter.StreamFileName), 0)
	if err != nil {
		t.Fatalf("a seat acs run must stream to its cycle workspace: %v", err)
	}
	claims = map[signalcenter.Code]signalcenter.Event{}
	for _, e := range chunk.Events {
		claims[e.Code] = e
	}
	return workspace, claims
}

func TestRunACSSuite_ASeatRunEmitsWaitAndHeldWithCallerSeatToTheStreamOfItsCycleAndStillPasses(t *testing.T) {
	t.Parallel()
	_, claims := seatACSRun(t)
	for _, code := range []signalcenter.Code{signalcenter.CodeHostVerifyLockWait, signalcenter.CodeHostVerifyLockHeld} {
		e, ok := claims[code]
		if !ok || e.Fields["caller"] != "seat" || e.Fields["source"] != "acs-suite" || e.Cycle != 7 {
			t.Errorf("%s = %+v (found %t), want caller seat, source acs-suite and cycle 7", code, e, ok)
		}
	}
}

func TestRunACSSuite_TheSeatClaimCarriesTheHolderShareAsTokensAndTheCPUOfTheHold(t *testing.T) {
	t.Setenv(ipcenv.FleetWidthKey, "10")
	t.Setenv(ipcenv.FleetLiveWidthKey, "")
	_, claims := seatACSRun(t)

	share := strconv.Itoa(lanebudget.HolderProcs(runtime.NumCPU(), 10))
	for _, code := range []signalcenter.Code{signalcenter.CodeHostVerifyLockWait, signalcenter.CodeHostVerifyLockHeld} {
		if got := claims[code].Fields["tokens"]; got != share {
			t.Errorf("%s tokens = %q, want %s (the holder share at width 10)", code, got, share)
		}
	}
	if claims[signalcenter.CodeHostVerifyLockHeld].Fields["cpu_ms"] == "" {
		t.Errorf("held fields = %v, want cpu_ms", claims[signalcenter.CodeHostVerifyLockHeld].Fields)
	}
}

func TestAcsSeatSignals_NeedsAProjectRootAndACycleToFindAWorkspace(t *testing.T) {
	t.Parallel()
	if acsSeatSignals("", 7) != nil || acsSeatSignals(t.TempDir(), 0) != nil {
		t.Error("a run with no project root or no cycle has no workspace, so no signal center")
	}
	if acsSeatSignals(t.TempDir(), 7) == nil {
		t.Error("a run with a project root and a cycle must stream to its workspace")
	}
}
