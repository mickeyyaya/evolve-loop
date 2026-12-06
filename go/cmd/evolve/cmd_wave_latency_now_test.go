package main

import (
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func latencyAtClock(t *testing.T, p wavePlane, now time.Time, args ...string) waveLatencyReport {
	t.Helper()
	h := newWaveHarness()
	env := h.env(p.root)
	env.now = func() time.Time { return now }
	h.stdout.Reset()
	h.stderr.Reset()
	full := append([]string{"--json", "--project-root", p.root}, args...)
	rc := runWaveLatency(env, full, &h.stdout, &h.stderr)
	return decodeLatency(t, h, rc)
}

func quietPoolPlane(t *testing.T, ended *time.Time) (wavePlane, time.Time) {
	t.Helper()
	p := newWavePlane(t)
	t0 := time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)
	p.write(".evolve/signals.ndjson", `{"pid":77,"ts":"2026-10-19T10:00:00Z","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"10","target":"10"}}`+"\n")
	p.write(".evolve/runs/cycle-1/signals.ndjson",
		`{"ts":"2026-10-19T10:00:00Z","kind":"phase.dispatched","phase":"build"}`+"\n"+
			`{"ts":"2026-10-19T10:10:00Z","kind":"phase.outcome","phase":"build","fields":{"verdict":"PASS"}}`+"\n")
	rec := wave.Record{Number: 1, RunID: "r1", CycleFloor: 0, PID: 77, StartedAt: t0, EndedAt: ended}
	if err := p.store().Save(rec); err != nil {
		t.Fatal(err)
	}
	return p, t0
}

func TestWaveLatency_AnOpenWaveWindowReachesNowWhenThePoolHasGoneQuiet(t *testing.T) {
	t.Parallel()
	p, t0 := quietPoolPlane(t, nil)

	got := latencyAtClock(t, p, t0.Add(2*time.Hour), "--wave", "1")

	if got.Slots.Window != 2*time.Hour || !near(got.Slots.UsedSlotHours, 20) || !near(got.Slots.AvgLive, 10) {
		t.Errorf("slots = %+v, want a 2h window, 20 used slot-hours and 10 live on average", got.Slots)
	}
}

func TestWaveLatency_AnEndedWaveWindowStopsAtItsEndNotAtNow(t *testing.T) {
	t.Parallel()
	end := time.Date(2026, 10, 19, 11, 0, 0, 0, time.UTC)
	p, t0 := quietPoolPlane(t, &end)

	got := latencyAtClock(t, p, t0.Add(30*time.Hour), "--wave", "1")

	if got.Slots.Window != time.Hour || !near(got.Slots.UsedSlotHours, 10) {
		t.Errorf("slots = %+v, want a 1h window and 10 used slot-hours", got.Slots)
	}
}
