package wavehealth

import (
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const CodeInWaveBrakeTrip signalcenter.Code = "LOOP_INWAVE_BRAKE_TRIP"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleLoop, CodeInWaveBrakeTrip, "the in-wave brake saw one fault slow the lanes of a running wave: the same WARN or ERROR abnormal-event kind in failure_policy.thresholds.in_wave_shared_fault_lanes lanes, with in_wave_stall_lines silent lane stalls inside in_wave_window_minutes and no ship (rule shared-fault), or no ship at in_wave_no_ship_minutes of wave age with live lanes (rule no-ship-age). fields.rule, kind, lanes, cycles and evidence name the fault. At stage shadow (kind loop.warning, applied=false) the event only records the would-trip. At stage enforce (kind loop.halt, applied=true) the loop-stop brake is engaged, so the pool launches no new lane, and fields.item names the one inbox item routed to the console. One trip for each wave and rule")
}

type TripReport struct {
	Wave    int
	Stage   policy.InWaveBrakeStage
	Finding InWaveFinding
	Item    string
}

func AnnounceTrip(publish func(signalcenter.Event), r TripReport) { publish(TripEvent(r)) }

func TripEvent(r TripReport) signalcenter.Event {
	applied := r.Stage == policy.InWaveBrakeEnforce
	kind, severity := signalcenter.KindLoopWarning, signalcenter.SeverityWarn
	if applied {
		kind, severity = signalcenter.KindLoopHalt, signalcenter.SeverityIncident
	}
	cycles := make([]string, 0, len(r.Finding.Cycles))
	for _, c := range r.Finding.Cycles {
		cycles = append(cycles, strconv.Itoa(c))
	}
	return signalcenter.Event{
		Module: signalcenter.ModuleLoop, Origin: "wavehealth.TripEvent", Kind: kind, Code: CodeInWaveBrakeTrip, Severity: severity,
		Reason: "in-wave brake " + r.Finding.Rule + " (stage " + string(r.Stage) + "): " + r.Finding.Evidence,
		Fields: map[string]string{
			"rule": r.Finding.Rule, "kind": r.Finding.Kind, "lanes": strings.Join(r.Finding.Lanes, ","), "cycles": strings.Join(cycles, ","),
			"evidence": r.Finding.Evidence, "stage": string(r.Stage), "applied": strconv.FormatBool(applied), "wave": strconv.Itoa(r.Wave), "item": r.Item,
		},
	}
}
