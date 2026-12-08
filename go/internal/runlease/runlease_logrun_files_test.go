package runlease

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRunsForLog_AFileInTheRunsDirIsNotARunDir(t *testing.T) {
	t.Parallel()
	runsDir := t.TempDir()
	seedRunDir(t, runsDir, "cycle-1", Lease{RunID: "run-a", LogRunID: linkedLogRunID})
	if err := os.WriteFile(filepath.Join(runsDir, "stray.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := RunsForLog(runsDir, linkedLogRunID)

	if want := []string{"run-a"}; !slices.Equal(got, want) {
		t.Fatalf("RunsForLog = %v, want %v", got, want)
	}
}
