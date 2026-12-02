package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	baseShipPass = `{"ts":"2026-12-01T10:00:00Z","pid":5,"phase":"ship","kind":"phase.dispatched"}
{"ts":"2026-12-01T10:40:00Z","pid":5,"phase":"ship","kind":"phase.outcome","fields":{"verdict":"PASS"}}
`
	baseShipFail = `{"ts":"2026-12-01T10:00:00Z","pid":5,"phase":"ship","kind":"phase.dispatched"}
{"ts":"2026-12-01T10:40:00Z","pid":5,"phase":"ship","kind":"phase.outcome","fields":{"verdict":"FAIL"}}
`
	baseGrant = `{"ts":"2026-12-01T10:01:00Z","pid":5,"phase":"ship","kind":"ship.warning","code":"SHIP_WINDOW_ACQUIRED","fields":{"holder":"ship","wait_ms":"90000","outcome":"acquired"}}
{"ts":"2026-12-01T10:20:00Z","pid":5,"phase":"ship","kind":"ship.warning","code":"SHIP_WINDOW_RELEASED","fields":{"holder":"ship","hold_ms":"1140000","outcome":"released"}}
`
)

func baseLatencyPlane(t *testing.T, cycles map[string]string) wavePlane {
	t.Helper()
	p := newWavePlane(t)
	p.write(".evolve/signals.ndjson", "")
	for name, body := range cycles {
		p.write(".evolve/runs/"+name+"/signals.ndjson", body)
	}
	return p
}

func runLatencyJSON(t *testing.T, p wavePlane, args ...string) (waveLatencyReport, string) {
	t.Helper()
	h := newWaveHarness()
	rc := h.run(append([]string{"latency", "--json", "--project-root", p.root}, args...)...)
	if rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, h.stderr.String())
	}
	var got waveLatencyReport
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v\n%s", err, h.stdout.String())
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, h.stdout.Bytes()); err != nil {
		t.Fatal(err)
	}
	return got, compact.String()
}

func TestWaveLatency_TheBaseReportsTheShipWindowWaitAndHoldOfTheWave(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseGrant})

	got, _ := runLatencyJSON(t, p, "--cycles", "1-1")

	w := got.Base.ShipWindow
	if w.N != 1 || w.WaitTotalS == nil || *w.WaitTotalS != 90 || w.HoldTotalS == nil || *w.HoldTotalS != 1140 || w.Coverage == nil || *w.Coverage != 1 || !w.Citable {
		t.Errorf("base.ship_window = %+v, want n 1, wait 90 s, hold 1140 s, coverage 1 and citable", w)
	}
}

func TestWaveLatency_TwoShipPassesWithAGrantInOneGiveHalfCoverageAndNoCitation(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseGrant, "cycle-2": baseShipPass})

	got, _ := runLatencyJSON(t, p, "--cycles", "1-2")

	w := got.Base.ShipWindow
	if w.Markers != 2 || w.Coverage == nil || *w.Coverage != 0.5 || w.Citable {
		t.Errorf("base.ship_window = markers %d coverage %v citable %v, want 2, 0.5, false", w.Markers, w.Coverage, w.Citable)
	}
}

func TestWaveLatency_AWaveWithNoWindowSignalGivesNullsInTheJSON(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass})

	_, raw := runLatencyJSON(t, p, "--cycles", "1-1")

	for _, want := range []string{`"base":{"ship_window":{"n":0`, `"wait_total_s":null`, `"wait_p90_s":null`, `"first_cycle":null`, `"citable":false`} {
		if !strings.Contains(raw, want) {
			t.Errorf("json lacks %s:\n%s", want, raw)
		}
	}
}

func TestWaveLatency_AGrantWithNoShipPassGivesNullCoverageAndStillExitsZero(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipFail + baseGrant})

	got, raw := runLatencyJSON(t, p, "--cycles", "1-1")

	w := got.Base.ShipWindow
	if w.N != 1 || w.Coverage != nil || w.Citable || !strings.Contains(raw, `"coverage":null`) {
		t.Errorf("base.ship_window = n %d coverage %v citable %v, want 1, null, false\n%s", w.N, w.Coverage, w.Citable, raw)
	}
}

func TestWaveLatency_TheTextReportHasAShipWindowBlock(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseGrant})
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	out := h.stdout.String()
	if rc != 0 || !strings.Contains(out, "ship-window: n 1, coverage 1.00 of 1 marker(s), citable yes") || !strings.Contains(out, "wait p50 1m30s") {
		t.Errorf("rc %d, text report lacks the ship-window block:\n%s", rc, out)
	}
}

func TestWaveLatency_AGrantWithNoReleaseShowsNoHoldAndNoCoverageWhenNoShipPassed(t *testing.T) {
	t.Parallel()
	grantOnly := strings.SplitAfter(baseGrant, "\n")[0]
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipFail + grantOnly})
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	if out := h.stdout.String(); rc != 0 || !strings.Contains(out, "ship-window: n 1, coverage none of 0 marker(s), citable no, wait p50 1m30s p90 1m30s, hold p90 none") {
		t.Errorf("rc %d, text report lacks the grant-only ship-window line:\n%s", rc, out)
	}
}

func TestWaveLatency_ARangeWhoseRunDirsCannotBeReadFailsWithAnIOExit(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	p.write(".evolve/signals.ndjson", "")
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	if rc != exitIO || !strings.Contains(h.stderr.String(), "runs") {
		t.Errorf("rc %d stderr %q, want the IO exit naming the runs dir", rc, h.stderr.String())
	}
}

func TestWaveLatency_ACallsFileThatCannotBeReadFailsWithAnIOExitAfterTheBaseIsRead(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseGrant})
	if err := os.MkdirAll(filepath.Join(p.root, ".evolve", "runs", "cycle-1", "llm-calls.ndjson"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	if rc != exitIO || !strings.Contains(h.stderr.String(), "llm-calls.ndjson") {
		t.Errorf("rc %d stderr %q, want the IO exit naming the calls file", rc, h.stderr.String())
	}
}

func TestWaveLatency_TheTextReportSaysSoWhenNoGrantWasRecorded(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass})
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	if out := h.stdout.String(); rc != 0 || !strings.Contains(out, "ship-window: no grant signal in the range (1 marker(s))") {
		t.Errorf("rc %d, text report lacks the empty ship-window line:\n%s", rc, out)
	}
}
