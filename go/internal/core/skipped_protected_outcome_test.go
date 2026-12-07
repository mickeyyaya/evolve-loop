package core

import (
	"context"
	"testing"
)

func TestRunCycle_TriageDropForProtectedSurfaceEndsSkippedProtected(t *testing.T) {
	t.Parallel()
	protectedDrop := `{"top_n":[],"dropped":[{"id":"guard-edit","reason":"protected-surface: go/internal/guards/phase.go — control-plane changes go through the console route (operator-gated), not lane top_n"}]}`
	cases := []struct {
		name        string
		decision    string
		wantVerdict string
	}{
		{"only-todo-dropped-as-protected", protectedDrop, CycleOutcomeSkippedProtected},
		{"unexplained-empty-commitment", `{"top_n":[]}`, CycleOutcomeSkippedUnknown},
		{"drop-with-another-reason", `{"top_n":[],"dropped":[{"id":"old","reason":"stale: already shipped"}]}`, CycleOutcomeSkippedUnknown},
		{"deferred-text-mentioning-protected-is-not-a-drop", `{"top_n":[],"deferred":[{"id":"x","reason":"source surface is protected"}]}`, CycleOutcomeSkippedUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runners := buildRunners(nil)
			runners[PhaseTriage] = triageDecisionRunner{verdict: VerdictPASS, decision: tc.decision}
			worktree := &fakeWorktree{path: t.TempDir()}
			orchestrator := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, runners, WithWorktreeProvisioner(worktree))

			result, err := orchestrator.RunCycle(context.Background(), CycleRequest{ProjectRoot: t.TempDir(), GoalHash: "protected-task"})
			if err != nil {
				t.Fatalf("RunCycle: %v", err)
			}
			if result.FinalVerdict != tc.wantVerdict {
				t.Errorf("FinalVerdict = %q, want %q", result.FinalVerdict, tc.wantVerdict)
			}
			if result.TerminationReason != CycleTerminationTriageNoWork {
				t.Errorf("TerminationReason = %q, want %q", result.TerminationReason, CycleTerminationTriageNoWork)
			}
		})
	}
}

func TestIsTriageNoWorkResult_CoversTheProtectedOutcome(t *testing.T) {
	t.Parallel()
	endedAtTriage := []Phase{PhaseScout, PhaseTriage}
	if !IsTriageNoWorkResult(CycleResult{FinalVerdict: CycleOutcomeSkippedProtected, TerminationReason: CycleTerminationTriageNoWork, PhasesRun: endedAtTriage}) {
		t.Error("a protected-surface no-work cycle must still take the planned no-work closeout")
	}
	if IsTriageNoWorkResult(CycleResult{FinalVerdict: CycleOutcomeSkippedProtected, TerminationReason: "operator-cancelled", PhasesRun: endedAtTriage}) {
		t.Error("the protected outcome without the triage no-work reason is not planned no-work")
	}
	if IsTriageNoWorkResult(CycleResult{FinalVerdict: CycleOutcomeSkippedProtected, TerminationReason: CycleTerminationTriageNoWork, PhasesRun: []Phase{PhaseScout, PhaseTriage, PhaseBuild}}) {
		t.Error("a cycle that built is not planned no-work")
	}
}

func TestShouldWarnSkippedUnknown_SilentForTheProtectedOutcome(t *testing.T) {
	t.Parallel()
	if shouldWarnSkippedUnknown(CycleResult{FinalVerdict: CycleOutcomeSkippedProtected, TerminationReason: CycleTerminationTriageNoWork}) {
		t.Error("a named protected outcome must not emit the unexplained-skip warning")
	}
}
