package observer

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/panewatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestNew_DefaultsTheBackgroundLimitLongerThanThePlainLimit(t *testing.T) {
	o := New(Config{}, io.Discard)
	if o.cfg.BackgroundStallS != DefaultBackgroundStallS || DefaultBackgroundStallS <= DefaultStallS {
		t.Errorf("BackgroundStallS=%v default=%v plain=%v", o.cfg.BackgroundStallS, DefaultBackgroundStallS, DefaultStallS)
	}
}

func TestWatch_BackgroundPaneStallsAtTheBackgroundLimitAndNamesTheJobs(t *testing.T) {
	t.Parallel()
	frozen := time.Now()
	snap := busySnapshot(frozen)
	snap.Busy, snap.BackgroundJobs = false, 2
	cfg := Config{
		StallS: 10 * time.Millisecond, BackgroundStallS: 80 * time.Millisecond, PollS: 5 * time.Millisecond, Cycle: 9, Phase: "router", Agent: "router",
		PaneWatch: func() (panewatch.Snapshot, bool, error) { return snap, true, nil },
	}
	var stall *Event
	for _, e := range watchFor(t, cfg, 500*time.Millisecond) {
		if e.Type == eventStallNoProgress {
			e := e
			stall = &e
			break
		}
	}
	if stall == nil || stall.BackgroundJobs != 2 || !strings.Contains(stall.Reason, "2 running shell") || !strings.Contains(stall.Reason, "idle at its prompt") || !strings.Contains(stall.Reason, "for 80ms") {
		t.Fatalf("stall = %+v, want a shell-naming stall with shells=2", stall)
	}
}

func TestPhaseStallSignal_ABackgroundStallCarriesTheLimitAndCount(t *testing.T) {
	center := signalcenter.New()
	a := &CoreAdapter{Signals: func() *signalcenter.Center { return center }}
	hook := a.phaseStallSignal(context.Background(), phaseWatch{phase: "build", stall: time.Minute, backgroundStall: time.Hour})
	hook(Event{Type: eventStallNoProgress, Source: sourcePane, Session: "s", BackgroundJobs: 3, Reason: "r"})
	evs := center.Recent()
	if len(evs) != 1 || evs[0].Fields["shells"] != "3" || evs[0].Fields["stall_s"] != "3600" {
		t.Fatalf("events = %+v, want shells=3 stall_s=3600", evs)
	}
}

func TestEvent_BackgroundJobsKeepTheLegacyWireKey(t *testing.T) {
	t.Parallel()
	var e Event
	if err := json.Unmarshal([]byte(`{"type":"stall_no_progress","shells":4}`), &e); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if e.BackgroundJobs != 4 {
		t.Errorf("BackgroundJobs = %d, want 4 from the shells key", e.BackgroundJobs)
	}
	out, err := json.Marshal(Event{BackgroundJobs: 5})
	if err != nil || !strings.Contains(string(out), `"shells":5`) {
		t.Errorf("event JSON = %s err=%v, want the shells key", out, err)
	}
}
