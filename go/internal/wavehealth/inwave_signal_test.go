package wavehealth

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func tripFinding() InWaveFinding {
	return InWaveFinding{Rule: RuleSharedFault, Kind: string(lockKind), Evidence: "lock in 3 cycles", Lanes: []string{"lane-a", "lane-b"}, Cycles: []int{2582, 2583, 2584}}
}

func TestTripEvent_ShadowIsAWarningThatNamesTheFaultTheLanesAndTheEvidence(t *testing.T) {
	t.Parallel()
	e := TripEvent(TripReport{Wave: 185, Stage: policy.InWaveBrakeShadow, Finding: tripFinding()})
	if e.Code != CodeInWaveBrakeTrip || e.Module != signalcenter.ModuleLoop {
		t.Fatalf("code %q module %q; want %q on the loop module", e.Code, e.Module, CodeInWaveBrakeTrip)
	}
	if e.Kind != signalcenter.KindLoopWarning || e.Severity != signalcenter.SeverityWarn {
		t.Errorf("shadow kind %q severity %q; a shadow trip must never read as a loop halt", e.Kind, e.Severity)
	}
	want := map[string]string{
		"rule": RuleSharedFault, "kind": string(lockKind), "lanes": "lane-a,lane-b", "cycles": "2582,2583,2584",
		"evidence": "lock in 3 cycles", "stage": "shadow", "applied": "false", "wave": "185", "item": "",
	}
	for k, v := range want {
		if got := e.Fields[k]; got != v {
			t.Errorf("field %s = %q, want %q", k, got, v)
		}
	}
	if e.Cycle != 0 {
		t.Errorf("cycle = %d; the trip is a wave event and must reach the project stream, not one cycle workspace", e.Cycle)
	}
}

func TestTripEvent_EnforceIsAnIncidentLoopHaltThatNamesTheItem(t *testing.T) {
	t.Parallel()
	e := TripEvent(TripReport{Wave: 185, Stage: policy.InWaveBrakeEnforce, Finding: tripFinding(), Item: "in-wave-brake-185-shared-fault"})
	if e.Kind != signalcenter.KindLoopHalt || e.Severity != signalcenter.SeverityIncident {
		t.Errorf("enforce kind %q severity %q; want loop.halt incident", e.Kind, e.Severity)
	}
	if e.Fields["applied"] != "true" || e.Fields["stage"] != "enforce" || e.Fields["item"] != "in-wave-brake-185-shared-fault" {
		t.Errorf("enforce fields = %v", e.Fields)
	}
}

func TestTripEvent_ANoShipFindingHasNoCycles(t *testing.T) {
	t.Parallel()
	e := TripEvent(TripReport{Wave: 7, Stage: policy.InWaveBrakeShadow, Finding: InWaveFinding{Rule: RuleNoShipAge, Evidence: "age"}})
	if e.Fields["cycles"] != "" || e.Fields["rule"] != RuleNoShipAge {
		t.Errorf("no-ship event = %+v", e)
	}
}

func TestAnnounceTrip_PublishesExactlyTheTripEvent(t *testing.T) {
	t.Parallel()
	report := TripReport{Wave: 185, Stage: policy.InWaveBrakeShadow, Finding: tripFinding()}
	var got []signalcenter.Event
	AnnounceTrip(func(e signalcenter.Event) { got = append(got, e) }, report)
	if len(got) != 1 || got[0].Code != CodeInWaveBrakeTrip || got[0].Fields["wave"] != "185" || got[0].Reason != TripEvent(report).Reason {
		t.Fatalf("published %+v; want the one trip event of the report", got)
	}
}

func TestCodeInWaveBrakeTrip_IsRegisteredOnTheLoopModule(t *testing.T) {
	t.Parallel()
	if _, ok := signalcenter.IsRegistered(CodeInWaveBrakeTrip); !ok {
		t.Fatalf("%s is not registered", CodeInWaveBrakeTrip)
	}
}
