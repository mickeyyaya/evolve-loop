package main

import (
	"strings"
	"testing"
)

const baseRecoveryHold = `{"ts":"2026-12-01T10:01:00Z","pid":5,"phase":"ship","kind":"ship.warning","code":"SHIP_WINDOW_ACQUIRED","fields":{"holder":"recovery","wait_ms":"1000","outcome":"acquired"}}
{"ts":"2026-12-01T10:13:00Z","pid":5,"kind":"phase.outcome","code":"ORCHESTRATOR_IDENTICAL_REBASE_SHADOW","fields":{"recheck_ms":"480000"}}
{"ts":"2026-12-01T10:21:00Z","pid":5,"phase":"ship","kind":"ship.warning","code":"SHIP_LAND_STARTED"}
{"ts":"2026-12-01T10:22:00Z","pid":5,"phase":"ship","kind":"ship.warning","code":"SHIP_WINDOW_RELEASED","fields":{"holder":"recovery","hold_ms":"1260000","outcome":"released"}}
`

func TestWaveLatency_TheJSONReportCarriesTheHoldSplitInsideTheShipWindow(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseRecoveryHold})

	got, _ := runLatencyJSON(t, p, "--cycles", "1-1")

	split := got.Base.ShipWindow.HoldSplit
	if split.Holds != 1 || split.Known != 1 || split.RebaseS != 240 || split.GatesS != 480 || split.ShipTryS != 480 || split.LandS != 60 || split.HoldS != 1260 {
		t.Errorf("base.ship_window.hold_split = %+v, want 1 known hold of 1260 s: rebase 240, gates 480, ship try 480, land 60", split)
	}
}

func TestWaveLatency_TheTextReportShowsTheHoldSplitInOneLine(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseRecoveryHold})
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	want := "hold-split: holds 1, known 1, unknown 0, hold 21m0s = rebase 4m0s + gates 8m0s + ship try 8m0s + land 1m0s\n"
	if out := h.stdout.String(); rc != 0 || !strings.Contains(out, want) {
		t.Errorf("rc %d, text report lacks %q:\n%s", rc, want, out)
	}
}

func TestWaveLatency_TheTextReportSaysWhenNoRecoveryHoldLiesInTheRange(t *testing.T) {
	t.Parallel()
	p := baseLatencyPlane(t, map[string]string{"cycle-1": baseShipPass + baseGrant})
	h := newWaveHarness()

	rc := h.run("latency", "--cycles", "1-1", "--project-root", p.root)

	if out := h.stdout.String(); rc != 0 || !strings.Contains(out, "hold-split: no recovery hold in the range\n") {
		t.Errorf("rc %d, text report lacks the empty hold-split line:\n%s", rc, out)
	}
}
