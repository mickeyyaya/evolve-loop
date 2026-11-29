package wavehealth

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchevents"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const (
	replayTick      = 2 * time.Minute
	replayHorizon   = 12 * time.Hour
	replayLiveLanes = 8
	wave182         = 182
	wave185         = 185
)

type replayEvent struct {
	Cycle    int    `json:"cycle"`
	Kind     string `json:"kind"`
	TS       string `json:"ts"`
	Severity string `json:"severity"`
}

type replayStall struct {
	Lane      string `json:"lane"`
	At        string `json:"at"`
	LastEvent string `json:"last_event"`
}

type replayWave struct {
	Wave   int           `json:"wave"`
	Start  string        `json:"start"`
	Ships  []string      `json:"ships"`
	Events []replayEvent `json:"events"`
	Stalls []replayStall `json:"stalls"`
}

func loadReplay(t *testing.T) []replayWave {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "replay", "waves.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out []replayWave
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var w replayWave
		if err := json.Unmarshal(sc.Bytes(), &w); err != nil {
			t.Fatal(err)
		}
		out = append(out, w)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func mustTime(t *testing.T, raw string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t.Fatalf("time %q: %v", raw, err)
	}
	return at
}

func (w replayWave) snapshotAt(t *testing.T, now time.Time) Snapshot {
	t.Helper()
	shipped := 0
	for _, raw := range w.Ships {
		if !mustTime(t, raw).After(now) {
			shipped++
		}
	}
	events := []CycleEvent{}
	for _, e := range w.Events {
		if !mustTime(t, e.TS).After(now) {
			events = append(events, CycleEvent{Cycle: e.Cycle, Event: dispatchevents.Event{EventType: dispatchevents.EventType(e.Kind), Severity: dispatchevents.Severity(e.Severity), Timestamp: e.TS}})
		}
	}
	stalls := []StallLine{}
	for _, s := range w.Stalls {
		if at := mustTime(t, s.At); !at.After(now) {
			last := mustTime(t, s.LastEvent)
			if last.After(now) {
				last = time.Time{}
			}
			stalls = append(stalls, StallLine{Lane: s.Lane, At: at, LastEvent: last})
		}
	}
	snap := healthy()
	snap.Now = now
	snap.Wave = Have(WaveFacts{Start: mustTime(t, w.Start), Shipped: shipped, PoolLive: Have(replayLiveLanes)})
	snap.Abnormal, snap.Stalls = Have(events), Have(stalls)
	return snap
}

func (w replayWave) firstTrip(t *testing.T, th policy.FailureThresholds) (InWaveFinding, time.Time, bool) {
	t.Helper()
	start := mustTime(t, w.Start)
	for now := start; now.Before(start.Add(replayHorizon)); now = now.Add(replayTick) {
		if f, ok := InWaveVerdict(w.snapshotAt(t, now), th); ok {
			return f, now, true
		}
	}
	return InWaveFinding{}, time.Time{}, false
}

func replayOf(t *testing.T, n int) replayWave {
	t.Helper()
	for _, w := range loadReplay(t) {
		if w.Wave == n {
			return w
		}
	}
	t.Fatalf("the replay fixture has no wave %d", n)
	return replayWave{}
}

func TestInWaveReplay_Wave185WouldTripBefore1000Z(t *testing.T) {
	t.Parallel()
	f, at, ok := replayOf(t, wave185).firstTrip(t, inWaveBounds)
	if !ok {
		t.Fatal("wave 185 never tripped")
	}
	t.Logf("wave 185 first trip at %s: %+v", at.Format(time.RFC3339), f)
	limit := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	if !at.Before(limit) {
		t.Fatalf("wave 185 first tripped at %s; want before %s", at, limit)
	}
	if f.Rule != RuleSharedFault || f.Kind != string(lockKind) || len(f.Cycles) < 3 {
		t.Errorf("wave 185 verdict %+v; want rule %s kind %s over 3 or more cycles", f, RuleSharedFault, lockKind)
	}
}

func TestInWaveReplay_Wave182IsARecordedWouldTripOfTheSameFault(t *testing.T) {
	t.Parallel()
	f, at, ok := replayOf(t, wave182).firstTrip(t, inWaveBounds)
	if !ok {
		t.Fatal("wave 182 no longer trips; the flip review reads this known false trip, so a change here needs that review")
	}
	t.Logf("wave 182 first trip at %s", at.Format(time.RFC3339))
	if f.Rule != RuleSharedFault || f.Kind != string(lockKind) {
		t.Errorf("wave 182 verdict %+v; want the verify lock shared fault", f)
	}
	if hour := at.Format("2006-01-02T15"); hour != "2026-11-19T22" && hour != "2026-11-19T23" {
		t.Errorf("wave 182 first tripped at %s; want the evening of 2026-11-19", at)
	}
}

func TestInWaveReplay_TheOtherRecordedWavesNeverTrip(t *testing.T) {
	t.Parallel()
	checked := 0
	for _, w := range loadReplay(t) {
		if w.Wave == wave182 || w.Wave == wave185 {
			continue
		}
		checked++
		if f, at, ok := w.firstTrip(t, inWaveBounds); ok {
			t.Errorf("wave %d tripped at %s: %+v", w.Wave, at, f)
		}
	}
	if checked < 12 {
		t.Fatalf("the replay checked %d healthy waves; the fixture lost waves", checked)
	}
}
