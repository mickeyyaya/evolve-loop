package panewatch

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTracker_BackgroundJobCountChangeRepublishesWithoutProgress(t *testing.T) {
	tr := NewTracker(identity())
	tr.Observe(Frame{Hash: "h1", Busy: true}, t0)
	later := t0.Add(time.Minute)
	snap, changed := tr.Observe(Frame{Hash: "h1", Busy: true, BackgroundJobs: 2}, later)
	if !changed || snap.BackgroundJobs != 2 || snap.ProgressAt != t0 {
		t.Errorf("a background job count change must republish without progress: changed=%v snap=%+v", changed, snap)
	}
}

func TestSnapshot_BackgroundJobsKeepTheLegacyWireKey(t *testing.T) {
	t.Parallel()
	var old Snapshot
	if err := json.Unmarshal([]byte(`{"agent":"build","shells":2}`), &old); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if old.BackgroundJobs != 2 {
		t.Errorf("BackgroundJobs = %d, want 2 from an old snapshot with shells:2", old.BackgroundJobs)
	}
	out, err := json.Marshal(Snapshot{BackgroundJobs: 3})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatalf("remarshal: %v", err)
	}
	if raw["shells"] != float64(3) {
		t.Errorf("snapshot wire key shells missing: %s", out)
	}
}
