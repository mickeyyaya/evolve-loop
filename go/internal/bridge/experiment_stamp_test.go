package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
)

func writeRunRecord(t *testing.T, ws string, record cyclestate.CycleState) {
	t.Helper()
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, core.RunStateFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLLMCallRow_CarriesTheArmsAndTheConfigHash(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	arms := []cyclestate.ExperimentArm{{Experiment: "exp-a", Arm: "treatment"}, {Experiment: "exp-b", Arm: "control"}}
	writeRunRecord(t, ws, cyclestate.CycleState{CycleID: 9, RunID: "run-9", Experiments: arms, ConfigHash: "abc123"})
	e := newTestEngine(Deps{Stderr: new(strings.Builder)})
	start := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	req := core.BridgeRequest{CLI: "codex", Agent: "build", Cycle: 9, RunID: "run-9", Workspace: ws}

	e.recordModelAttempt(req, "auto", ExitOK, start, start.Add(time.Second), modelDispatch{}, "", &core.BridgeResponse{})

	row := lastLedgerRecord(t, ws)
	if !reflect.DeepEqual(row.Experiments, arms) || row.ConfigHash != "abc123" {
		t.Fatalf("row carries %+v %q, want %+v abc123", row.Experiments, row.ConfigHash, arms)
	}
}

func TestLLMCallRow_CarriesTheHarnessVersion(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeRunRecord(t, ws, cyclestate.CycleState{CycleID: 9, RunID: "run-9", ConfigHash: "abc123", HarnessVersion: "hv-judge-1"})
	e := newTestEngine(Deps{Stderr: new(strings.Builder)})
	start := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	req := core.BridgeRequest{CLI: "codex", Agent: "build", Cycle: 9, RunID: "run-9", Workspace: ws}

	e.recordModelAttempt(req, "auto", ExitOK, start, start.Add(time.Second), modelDispatch{}, "", &core.BridgeResponse{})

	row := lastLedgerRecord(t, ws)
	if row.HarnessVersion != "hv-judge-1" || row.ConfigHash != "abc123" {
		t.Fatalf("row carries harness_version %q config_hash %q, want hv-judge-1 abc123", row.HarnessVersion, row.ConfigHash)
	}
}

func TestLLMCallRow_NoRunRecordOrAnUnstampedOneAddsNoFields(t *testing.T) {
	t.Parallel()
	e := newTestEngine(Deps{Stderr: new(strings.Builder)})
	start := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)

	bare := t.TempDir()
	e.recordModelAttempt(core.BridgeRequest{CLI: "codex", Agent: "build", Workspace: bare}, "auto", ExitOK, start, start, modelDispatch{}, "", &core.BridgeResponse{})
	unstamped := t.TempDir()
	writeRunRecord(t, unstamped, cyclestate.CycleState{CycleID: 2})
	e.recordModelAttempt(core.BridgeRequest{CLI: "codex", Agent: "build", Workspace: unstamped}, "auto", ExitOK, start, start, modelDispatch{}, "", &core.BridgeResponse{})

	for _, ws := range []string{bare, unstamped} {
		row := lastLedgerRecord(t, ws)
		if row.Experiments != nil || row.ConfigHash != "" || row.HarnessVersion != "" {
			t.Fatalf("%s: row carries %+v %q %q with no stamp in the run record", ws, row.Experiments, row.ConfigHash, row.HarnessVersion)
		}
	}
}
