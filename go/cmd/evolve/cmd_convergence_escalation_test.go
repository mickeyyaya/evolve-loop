package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/convergence"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestCmd_ConvergenceDecide_EscalationSignalsAndEnforceExit(t *testing.T) {
	t.Parallel()

	writeFixture := func(t *testing.T, stage, stateJSON string) (string, string) {
		t.Helper()
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
			t.Fatal(err)
		}
		inboxtest.WritePolicy(t, root, `{"workflow":{"convergence":{"stage":"`+stage+`"}}}`)
		roundsPath := filepath.Join(root, "rounds.json")
		roundsBody := `{"loop":"console-lane","subject":"task-esc","round":0,"rounds":[{"index":0,"findings":[{"id":"h1","severity":"HIGH","status":"OPEN","class":"correctness"}]}]}`
		if err := os.WriteFile(roundsPath, []byte(roundsBody), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".evolve", "state.json"), []byte(stateJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		return root, roundsPath
	}

	runAt := func(root string, args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		rc := runConvergenceWithRoot(append([]string{"decide"}, args...), root, &stdout, &stderr)
		return rc, stdout.String(), stderr.String()
	}

	root3, rounds3 := writeFixture(t, "enforce", `{"blockCounts":{"task-esc":{"blocks":3}}}`)
	rc, stdout, stderr := runAt(root3, "--input", rounds3, "--json")
	if rc != 0 || decodeDecision(t, stdout).Action != convergence.ActionContinue || strings.Contains(stderr, "CONVERGENCE_") {
		t.Fatalf("three blocks at enforce: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
	}

	root4, rounds4 := writeFixture(t, "shadow", `{"blockCounts":{"task-esc":{"blocks":4}}}`)
	rc, stdout, stderr = runAt(root4, "--input", rounds4, "--json")
	if rc != 0 || decodeDecision(t, stdout).Action != convergence.ActionRedesign {
		t.Fatalf("four blocks at shadow: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
	}
	gotText := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(stderr), "convergence decide: CONVERGENCE_REDESIGN: "))
	want := signalcenter.SixParts{
		Operation: "convergence-decide: convergence decision",
		Item:      "subject task-esc, 4 blocks",
		Cause:     "the subject has 4 blocks, past the limit of 3, and the findings of round 0 are still open at the blocking bar",
		Evidence:  rounds4 + " and blockCounts[task-esc] in .evolve/state.json",
		Impact:    "informational: stage shadow, the decision output and the exit code do not change",
		NextStep:  "Console: write a design card for the subject and run the architecture review before any new code (ADR-0126 decision 15)",
	}
	if err := signalcenter.CompareSixParts(gotText, want); err != nil {
		t.Errorf("shadow redesign six parts: %v", err)
	}

	rootOp, roundsOp := writeFixture(t, "enforce", `{"blockCounts":{"task-esc":{"blocks":4,"redesigns":1}}}`)
	rc, stdout, stderr = runAt(rootOp, "--input", roundsOp)
	if rc != 11 || !strings.Contains(stdout, "ToOperator") {
		t.Fatalf("enforce ToOperator: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
	}
	gotOp := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(stderr), "convergence decide: CONVERGENCE_TO_OPERATOR: "))
	wantOp := signalcenter.SixParts{
		Operation: "convergence-decide: convergence decision",
		Item:      "subject task-esc, 4 blocks",
		Cause:     "the subject has 4 blocks after 1 redesign, past the limit of 3 again, and the findings of round 0 are still open at the blocking bar",
		Evidence:  roundsOp + " and blockCounts[task-esc] in .evolve/state.json",
		Impact:    "blocked: stage enforce, the verb exits 11 and the subject gets no further fix round",
		NextStep:  "Operator: decide the subject; no second automatic redesign runs (ADR-0126 decision 15)",
	}
	if err := signalcenter.CompareSixParts(gotOp, wantOp); err != nil {
		t.Errorf("enforce ToOperator six parts: %v", err)
	}
}
