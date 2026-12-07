package cyclestate

import "testing"

func TestSkippedOutcome(t *testing.T) {
	t.Parallel()
	protected := "protected-surface: go/internal/guards/phase.go — control-plane changes go through the console route (operator-gated), not lane top_n"
	cases := []struct {
		name        string
		dropReasons []string
		want        string
	}{
		{"only-todo-dropped-for-protected-surface", []string{protected}, CycleOutcomeSkippedProtected},
		{"every-dropped-todo-is-protected", []string{protected, protected}, CycleOutcomeSkippedProtected},
		{"no-drop-reason-is-unexplained", nil, CycleOutcomeSkippedUnknown},
		{"empty-slice-is-unexplained", []string{}, CycleOutcomeSkippedUnknown},
		{"other-drop-reason-is-unexplained", []string{"stale: duplicate of a shipped item"}, CycleOutcomeSkippedUnknown},
		{"mixed-reasons-are-not-all-protected", []string{protected, "stale: duplicate of a shipped item"}, CycleOutcomeSkippedUnknown},
		{"blank-reason-is-unexplained", []string{"  "}, CycleOutcomeSkippedUnknown},
		{"protected-word-without-the-tag-is-unexplained", []string{"the source surface is protected"}, CycleOutcomeSkippedUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SkippedOutcome(tc.dropReasons); got != tc.want {
				t.Errorf("SkippedOutcome(%q) = %q, want %q", tc.dropReasons, got, tc.want)
			}
		})
	}
}

func TestSkippedProtectedIsADistinctNamedOutcome(t *testing.T) {
	t.Parallel()
	if CycleOutcomeSkippedProtected != "SKIPPED_PROTECTED" {
		t.Errorf("CycleOutcomeSkippedProtected = %q, want SKIPPED_PROTECTED", CycleOutcomeSkippedProtected)
	}
	if CycleOutcomeSkippedProtected == CycleOutcomeSkippedUnknown {
		t.Error("the protected outcome must differ from SKIPPED_UNKNOWN")
	}
	if IsVerdict(CycleOutcomeSkippedProtected) {
		t.Error("a cycle outcome is not a phase verdict")
	}
}
