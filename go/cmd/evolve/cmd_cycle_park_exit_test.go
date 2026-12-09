package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
)

func TestParkedLaneExit_ASignalledLaneThatParkedIsDeferredNotFailed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	runDir := filepath.Join(root, ".evolve", "runs", "cycle-9")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cyclestate.WriteParkRecord(runDir, cyclestate.ParkRecord{Cycle: 9, Phase: "build", OwnerPID: 777}); err != nil {
		t.Fatal(err)
	}

	if got := parkedLaneExit(root, 777, -1); got != fleet.ExitDeferred {
		t.Errorf("exit of a parked lane = %d, want %d", got, fleet.ExitDeferred)
	}
	if got := parkedLaneExit(root, 778, -1); got != -1 {
		t.Errorf("exit of an unparked signalled lane = %d, want -1", got)
	}
	if got := parkedLaneExit(root, 777, 0); got != 0 {
		t.Errorf("exit 0 = %d, want 0", got)
	}
}

func TestParkedLaneExit_ARecordOfAnEarlierParkNeverDefersAFailureOfAReusedPid(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	runDir := filepath.Join(root, ".evolve", "runs", "cycle-7")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	if err := cyclestate.WriteParkRecord(runDir, cyclestate.ParkRecord{Cycle: 7, Phase: "build", OwnerPID: 777, ParkedAt: stale}); err != nil {
		t.Fatal(err)
	}

	if got := parkedLaneExit(root, 777, 1); got != 1 {
		t.Errorf("exit of a lane whose pid matches a day-old park record = %d, want 1: the real failure must not be hidden as deferred", got)
	}
}
