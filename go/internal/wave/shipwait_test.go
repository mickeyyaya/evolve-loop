package wave_test

import (
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const (
	waitingFields = `"beat_ms":"300000","wait_ms":"90000","position":"2","queue_len":"5","owner_pid":"77"`
	waitingCode   = string(signalcenter.CodeShipWindowWaiting)
	otherCode     = "REPAIR_HANDOFF"
)

func readOneCycle(t *testing.T, stream string) wave.Cycle {
	t.Helper()
	p := newPlane(t)
	p.write(".evolve/runs/cycle-6/cycle-state.json", `{"cycle_id":6,"phase":"ship"}`)
	p.write(".evolve/runs/cycle-6/signals.ndjson", stream)
	got, _ := wave.ReadCycles(p.root, 0, 0)
	if len(got) != 1 {
		t.Fatalf("ReadCycles = %+v, want one cycle", got)
	}
	return got[0]
}

func TestReadCycles_ACycleCarriesTheLastBeatAndTheLastNonBeatEventOfTheLane(t *testing.T) {
	t.Parallel()

	got := readOneCycle(t,
		eventAt(1, "ship.warning", waitingCode, `"beat_ms":"1","wait_ms":"1","position":"9","queue_len":"9","owner_pid":"1"`)+
			eventAt(2, "phase.outcome", otherCode, "")+
			eventAt(20, "ship.warning", waitingCode, waitingFields)+
			eventAt(10, "ship.warning", waitingCode, `"beat_ms":"1"`)+
			eventAt(0, "phase.outcome", otherCode, "")).ShipWait

	want := wave.ShipWait{
		LastBeat: clock(20), LastActive: clock(2),
		Beat: 5 * time.Minute, Wait: 90 * time.Second, Position: 2, QueueLen: 5, OwnerPID: 77,
	}
	if got != want {
		t.Fatalf("ShipWait = %+v, want %+v: the latest beat and the latest other event win, in any stream order", got, want)
	}
}

func TestReadCycles_ACycleWithNoBeatHasNoShipWaitEvenWithActivity(t *testing.T) {
	t.Parallel()

	got := readOneCycle(t, eventAt(1, "phase.outcome", otherCode, `"path":"rebind"`)).ShipWait

	if got != (wave.ShipWait{}) {
		t.Fatalf("ShipWait = %+v, want the zero value: activity matters only to a lane that beat", got)
	}
}

func TestReadCycles_AMissingWaitFieldReadsAsZero(t *testing.T) {
	t.Parallel()

	got := readOneCycle(t, eventAt(5, "ship.window", waitingCode, "")).ShipWait

	if got.LastBeat != clock(5) || got.Beat != 0 || got.Position != 0 || got.OwnerPID != 0 {
		t.Fatalf("ShipWait = %+v, want a beat at minute 5 with every field zero", got)
	}
}

func TestReadCycles_AShipWindowEventWithAnUnreadableTimeIsIgnored(t *testing.T) {
	t.Parallel()
	torn := `{"schema_version":"1.0","seq":1,"pid":1,"ts":"not a time","module":"loop","origin":"x","kind":"ship.window","code":"` +
		waitingCode + `","severity":"INFO","reason":"r","fields":{` + waitingFields + `}}` + "\n"

	got := readOneCycle(t, torn).ShipWait

	if got != (wave.ShipWait{}) {
		t.Fatalf("ShipWait = %+v, want the zero value: an event with no time cannot order a beat", got)
	}
}

func TestShipWait_IsListedOnlyWhenABeatWasRead(t *testing.T) {
	t.Parallel()
	if (wave.ShipWait{LastActive: clock(1)}).Beaten() {
		t.Error("a grant with no beat is not a wait")
	}
	if !(wave.ShipWait{LastBeat: clock(1)}).Beaten() {
		t.Error("a beat is a wait")
	}
}
