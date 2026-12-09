package cyclestate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteParkRecord_ForcesTheParkedOutcomeAndParkedOwnerFindsIt(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	runDir := filepath.Join(runs, "cycle-7")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := WriteParkRecord(runDir, ParkRecord{Cycle: 7, Phase: "build", Outcome: "FAIL", Reason: "r", OwnerPID: 4242}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(runDir, ParkFileName))
	if err != nil || !strings.Contains(string(raw), `"outcome": "`+OutcomeParked+`"`) {
		t.Fatalf("park record = %q, %v, want outcome %s", raw, err, OutcomeParked)
	}
	if !ParkedOwner(runs, 4242) {
		t.Error("ParkedOwner(4242) = false, want true")
	}
	if ParkedOwner(runs, 99) || ParkedOwner(runs, 0) || ParkedOwner(filepath.Join(runs, "none"), 4242) {
		t.Error("ParkedOwner matched a pid that parked nothing")
	}
}

func TestWriteParkRecord_ReportsARecordPathThatCannotBePublished(t *testing.T) {
	t.Parallel()
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, ParkFileName, "held"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteParkRecord(runDir, ParkRecord{Cycle: 7}); err == nil {
		t.Fatal("WriteParkRecord over a directory = nil error")
	}
}

func TestParkedOwner_SkipsRunsWithNoRecordAnUnreadableRecordOrAnotherOutcome(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	for name, body := range map[string]string{"cycle-1": "", "cycle-2": "{not json", "cycle-3": `{"owner_pid":4242,"outcome":"FAIL"}`} {
		dir := filepath.Join(runs, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if body != "" {
			if err := os.WriteFile(filepath.Join(dir, ParkFileName), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if ParkedOwner(runs, 4242) {
		t.Error("ParkedOwner matched a run that never parked")
	}
}

func TestParkedOwner_IgnoresARecordOfAnEarlierParkButHonoursAFreshOne(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	cases := []struct {
		dir      string
		pid      int
		parkedAt time.Time
		want     bool
	}{
		{"cycle-1", 4242, time.Now().Add(-24 * time.Hour), false},
		{"cycle-2", 4243, time.Now(), true},
	}
	for _, c := range cases {
		runDir := filepath.Join(runs, c.dir)
		if err := os.MkdirAll(runDir, 0o755); err != nil {
			t.Fatal(err)
		}
		rec := ParkRecord{Cycle: 1, Phase: "build", OwnerPID: c.pid, ParkedAt: c.parkedAt.UTC().Format(time.RFC3339)}
		if err := WriteParkRecord(runDir, rec); err != nil {
			t.Fatal(err)
		}
		if got := ParkedOwner(runs, c.pid); got != c.want {
			t.Errorf("ParkedOwner(%d) with a record parked at %s = %v, want %v", c.pid, rec.ParkedAt, got, c.want)
		}
	}
}

func TestClearParkRecord_RemovesTheRecordAndToleratesNone(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	runDir := filepath.Join(runs, "cycle-3")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteParkRecord(runDir, ParkRecord{Cycle: 3, Phase: "build", OwnerPID: 4242}); err != nil {
		t.Fatal(err)
	}
	if err := ClearParkRecord(runDir); err != nil {
		t.Fatal(err)
	}
	if ParkedOwner(runs, 4242) {
		t.Error("ParkedOwner matched a cleared record")
	}
	if err := ClearParkRecord(runDir); err != nil {
		t.Errorf("clearing a missing record = %v, want nil", err)
	}
}

func TestClearParkRecord_ReportsARecordPathThatCannotBeRemoved(t *testing.T) {
	t.Parallel()
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, ParkFileName, "held"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ClearParkRecord(runDir); err == nil {
		t.Fatal("ClearParkRecord over a non-empty directory = nil error")
	}
}

func TestParkedOwner_HonoursARecordInsideTheParkFreshnessWindowOnly(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	cases := []struct {
		dir  string
		pid  int
		age  time.Duration
		want bool
	}{
		{"cycle-1", 4242, ParkFreshness + time.Minute, false},
		{"cycle-2", 4243, ParkFreshness - time.Minute, true},
	}
	for _, c := range cases {
		runDir := filepath.Join(runs, c.dir)
		if err := os.MkdirAll(runDir, 0o755); err != nil {
			t.Fatal(err)
		}
		rec := ParkRecord{Cycle: 1, Phase: "build", OwnerPID: c.pid, ParkedAt: time.Now().Add(-c.age).UTC().Format(time.RFC3339)}
		if err := WriteParkRecord(runDir, rec); err != nil {
			t.Fatal(err)
		}
		if got := ParkedOwner(runs, c.pid); got != c.want {
			t.Errorf("ParkedOwner(%d) with a record %s old = %v, want %v", c.pid, c.age, got, c.want)
		}
	}
}
