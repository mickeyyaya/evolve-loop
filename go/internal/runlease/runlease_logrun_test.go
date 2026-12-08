package runlease

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const linkedLogRunID = "20261209T101500Z"

func seedRunDir(t *testing.T, runsDir, name string, l Lease) {
	t.Helper()
	dir := filepath.Join(runsDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, l, t0); err != nil {
		t.Fatal(err)
	}
}

func TestRunsForLog_MapsALogRunToTheRunIDOfEveryLeaseThatCarriesIt(t *testing.T) {
	t.Parallel()
	runsDir := t.TempDir()
	seedRunDir(t, runsDir, "cycle-3", Lease{RunID: "run-c", LogRunID: linkedLogRunID})
	seedRunDir(t, runsDir, "cycle-1", Lease{RunID: "run-a", LogRunID: linkedLogRunID})
	seedRunDir(t, runsDir, "cycle-2", Lease{RunID: "run-b", LogRunID: "20261208T090000Z"})

	got := RunsForLog(runsDir, linkedLogRunID)

	if want := []string{"run-a", "run-c"}; !slices.Equal(got, want) {
		t.Fatalf("RunsForLog = %v, want %v (the runs of that log dir, in run dir order)", got, want)
	}
}

func TestRunsForLog_ALogRunWithNoLinkedLeaseMapsToNothing(t *testing.T) {
	t.Parallel()
	runsDir := t.TempDir()
	seedRunDir(t, runsDir, "cycle-1", Lease{RunID: "run-a", LogRunID: linkedLogRunID})
	seedRunDir(t, runsDir, "cycle-2", Lease{RunID: "run-unlinked"})
	if err := os.MkdirAll(filepath.Join(runsDir, "cycle-3"), 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, runsDir, logRunID string
	}{
		{"an unknown log run", runsDir, "20200101T000000Z"},
		{"an empty log run id never matches the unlinked lease", runsDir, ""},
		{"a runs dir that does not exist", filepath.Join(runsDir, "absent"), linkedLogRunID},
	}
	for _, tc := range cases {
		if got := RunsForLog(tc.runsDir, tc.logRunID); len(got) != 0 {
			t.Errorf("%s: RunsForLog = %v, want nothing", tc.name, got)
		}
	}
}

func TestRunsForLog_ACorruptLeaseIsSkippedAndTheValidLeasesStillMap(t *testing.T) {
	t.Parallel()
	runsDir := t.TempDir()
	seedRunDir(t, runsDir, "cycle-1", Lease{RunID: "run-a", LogRunID: linkedLogRunID})
	corrupt := filepath.Join(runsDir, "cycle-2")
	if err := os.MkdirAll(corrupt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(PathIn(corrupt), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedRunDir(t, runsDir, "cycle-3", Lease{LogRunID: linkedLogRunID})

	got := RunsForLog(runsDir, linkedLogRunID)

	if want := []string{"run-a"}; !slices.Equal(got, want) {
		t.Fatalf("RunsForLog = %v, want %v (a corrupt lease and a lease with no run id name no run)", got, want)
	}
}

func TestLease_TheLogRunIDRoundTripsAndAnOlderLeaseStillReads(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := Write(dir, Lease{RunID: "run-a", OwnerPID: 7, LogRunID: linkedLogRunID}, t0); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Read(dir)
	if err != nil || !ok || got.LogRunID != linkedLogRunID || got.RunID != "run-a" || got.OwnerPID != 7 {
		t.Fatalf("Read = (%+v, %v, %v), want the lease with its log run id", got, ok, err)
	}

	older := t.TempDir()
	if err := os.WriteFile(PathIn(older), []byte(`{"run_id":"run-old","owner_pid":3,"heartbeat_at":"2026-06-12T12:00:00Z"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, ok, err := Read(older)
	if err != nil || !ok || old.RunID != "run-old" || old.LogRunID != "" {
		t.Fatalf("Read of a lease from before the link = (%+v, %v, %v), want it read with an empty log run id", old, ok, err)
	}

	unlinked := t.TempDir()
	if err := Write(unlinked, Lease{RunID: "run-b"}, t0); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(PathIn(unlinked))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, has := fields["log_run_id"]; has {
		t.Errorf("a lease with no log run id wrote the key log_run_id: %s", raw)
	}
}

func TestBindLogRun_BindsTheLogRunIDOfOneRunsDirUntilReleased(t *testing.T) {
	t.Parallel()
	runsDir, otherDir := t.TempDir(), t.TempDir()

	release := BindLogRun(runsDir, linkedLogRunID)

	if got := BoundLogRun(runsDir); got != linkedLogRunID {
		t.Fatalf("BoundLogRun after the bind = %q, want %q", got, linkedLogRunID)
	}
	if got := BoundLogRun(runsDir + string(filepath.Separator)); got != linkedLogRunID {
		t.Errorf("BoundLogRun of the same dir with a trailing separator = %q, want %q", got, linkedLogRunID)
	}
	if got := BoundLogRun(otherDir); got != "" {
		t.Errorf("BoundLogRun of an unbound runs dir = %q, want none", got)
	}
	release()
	if got := BoundLogRun(runsDir); got != "" {
		t.Errorf("BoundLogRun after the release = %q, want none", got)
	}
}

func TestBindLogRun_AReleaseRestoresTheBindingItReplaced(t *testing.T) {
	t.Parallel()
	runsDir := t.TempDir()
	releaseOuter := BindLogRun(runsDir, linkedLogRunID)
	defer releaseOuter()

	releaseInner := BindLogRun(runsDir, "20261208T090000Z")
	if got := BoundLogRun(runsDir); got != "20261208T090000Z" {
		t.Fatalf("BoundLogRun under the inner bind = %q", got)
	}
	releaseInner()

	if got := BoundLogRun(runsDir); got != linkedLogRunID {
		t.Errorf("BoundLogRun after the inner release = %q, want the outer %q", got, linkedLogRunID)
	}
}

func TestBindLogRun_AnEmptyLogRunIDBindsNothing(t *testing.T) {
	t.Parallel()
	runsDir := t.TempDir()
	releaseOuter := BindLogRun(runsDir, linkedLogRunID)
	defer releaseOuter()

	release := BindLogRun(runsDir, "")
	release()

	if got := BoundLogRun(runsDir); got != linkedLogRunID {
		t.Errorf("an empty bind changed the binding to %q, want %q kept", got, linkedLogRunID)
	}
}
