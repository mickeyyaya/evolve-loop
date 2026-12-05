package bridge

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLaneItemIDs_ReadsTodoIDsAndYieldsNilOnMissingOrMalformedScope(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if got := laneItemIDs(ws); got != nil {
		t.Fatalf("missing scope file: got %v, want nil", got)
	}
	if err := os.WriteFile(filepath.Join(ws, "lane-scope.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := laneItemIDs(ws); got != nil {
		t.Fatalf("malformed scope file: got %v, want nil", got)
	}
	writeLaneScope(t, ws, "a", "b")
	if got := laneItemIDs(ws); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("valid scope file: got %v, want [a b]", got)
	}
}

func TestWriteEscalationReportWith_FailsWhenTheWorkspaceIsMissingAndWritesWhenItExists(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	report := escalationReport{Phase: "build", Cycle: 1}
	if err := writeEscalationReportWith(filepath.Join(ws, "absent"), report); err == nil {
		t.Fatal("missing workspace: want an error, got nil")
	}
	if err := writeEscalationReportWith(ws, report); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws, "build-escalation-report.json")); err != nil {
		t.Fatal(err)
	}
}
