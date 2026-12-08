package lanetime

import (
	"fmt"
	"slices"
	"time"
)

const (
	StatusOK      = "ok"
	StatusBreach  = "breach"
	StatusLeftOut = "left_out"

	CodeQuotaPaused        = "ORCHESTRATOR_QUOTA_PAUSED"
	CodeMainRedParked      = "GATE_REPO_MAIN_RED_PARKED"
	CodeSupplyShort        = "LOOP_ORCH_SUPPLY_SHORT"
	CodeHostVerifyLockWait = "HOST_VERIFY_LOCK_WAIT"
	CallerGate             = "gate"
	BrakeStopReason        = "loop_operator_brake"
	kindLoopHalt           = "loop.halt"
	BreachRunToAlarm       = 2
	phaseShip              = "ship"
)

var parks = []struct{ code, reason string }{
	{CodeQuotaPaused, "quota pause"},
	{CodeMainRedParked, "main red park"},
}

func parkCode(code string) bool {
	for _, p := range parks {
		if p.code == code {
			return true
		}
	}
	return false
}

type Mark struct {
	At         time.Time
	PID        int
	Code       string
	Kind       string
	StopReason string
}

type Bounds struct {
	MinLiveShare float64
	MaxGateShare float64
}

type WaveInput struct {
	Number  int
	PID     int
	Start   time.Time
	End     time.Time
	Cycles  []Cycle
	Samples []Sample
	Marks   []Mark
}

type Verdict struct {
	Wave          int      `json:"wave"`
	Status        string   `json:"status"`
	Reasons       []string `json:"reasons,omitempty"`
	LiveShare     float64  `json:"live_share"`
	GateShare     float64  `json:"gate_share"`
	LockWaitShare float64  `json:"lock_wait_share"`

	LockWaitGateShare float64 `json:"lock_wait_gate_share"`
}

func (w WaveInput) owns(m Mark) bool {
	if w.PID > 0 && m.PID == w.PID {
		return true
	}
	return !m.At.Before(w.Start) && !m.At.After(w.End)
}

func (w WaveInput) marks() []Mark {
	var own []Mark
	for _, m := range w.Marks {
		if w.owns(m) {
			own = append(own, m)
		}
	}
	return own
}

func (w WaveInput) pauseReasons(marks []Mark) []string {
	var reasons []string
	var seen []string
	for _, c := range w.Cycles {
		seen = append(seen, c.Parks...)
		if c.Paused && len(c.Parks) == 0 {
			seen = append(seen, CodeQuotaPaused)
		}
	}
	for _, m := range marks {
		if parkCode(m.Code) {
			seen = append(seen, m.Code)
		}
	}
	for _, p := range parks {
		if slices.Contains(seen, p.code) {
			reasons = append(reasons, p.reason)
		}
	}
	for _, m := range marks {
		switch {
		case m.Kind != kindLoopHalt:
		case m.StopReason == BrakeStopReason:
			reasons = append(reasons, "operator brake ("+BrakeStopReason+")")
		case m.StopReason != "":
			reasons = append(reasons, "loop stop_reason "+m.StopReason)
		default:
			reasons = append(reasons, "loop stop (halt signal without a stop_reason)")
		}
	}
	return reasons
}

func supplyShort(marks []Mark) bool {
	for _, m := range marks {
		if m.Code == CodeSupplyShort {
			return true
		}
	}
	return false
}

type phaseTotals struct {
	span, gate, lockWait, lockWaitGate, topGate time.Duration
	topPhase                                    string
}

func totalPhases(stats []PhaseStat) phaseTotals {
	var t phaseTotals
	for _, p := range stats {
		t.span += p.Time
		t.lockWait += p.LockWait
		t.lockWaitGate += p.LockWaitGate
		if p.Phase == phaseShip {
			continue
		}
		net := p.Host - p.LockWait
		t.gate += net
		if net > t.topGate {
			t.topGate, t.topPhase = net, p.Phase
		}
	}
	return t
}

func Check(w WaveInput, b Bounds) Verdict {
	v := Verdict{Wave: w.Number, Status: StatusOK}
	leftOut := func(reasons ...string) Verdict {
		v.Status, v.Reasons = StatusLeftOut, reasons
		return v
	}
	if w.End.IsZero() {
		return leftOut("wave still open")
	}
	marks := w.marks()
	if reasons := w.pauseReasons(marks); len(reasons) > 0 {
		return leftOut(reasons...)
	}
	samples, from, to := WaveSamples(w.Samples, w.PID, w.Start, w.End)
	slots := SlotUse(samples, from, to, time.Time{})
	phases := Phases(w.Cycles)
	t := totalPhases(phases.Phases)
	span, gate, lockWait, topGate, topPhase := t.span, t.gate, t.lockWait, t.topGate, t.topPhase
	if slots.Window == 0 && span == 0 {
		return leftOut("no orchestration sample and no phase span lie in the wave")
	}
	var breaches, excused []string
	if slots.Window > 0 {
		v.LiveShare = slots.Utilization
		if !supplyShort(marks) && v.LiveShare < b.MinLiveShare {
			judged := slots.CapacitySlotHours - excusedIdleSlotHours(samples, from, to)
			if judged <= 0 || ratio(slots.UsedSlotHours, judged) >= b.MinLiveShare {
				excused = append(excused, fmt.Sprintf("live lanes %.1f%% of the target, idle only from supply_empty, family_held, operator_stop, system_halt or run_cap", v.LiveShare*100))
			} else {
				breaches = append(breaches, fmt.Sprintf("live lanes %.1f%% of the target, below the floor of %.1f%%", v.LiveShare*100, b.MinLiveShare*100))
			}
		}
	}
	if span > 0 {
		v.LockWaitShare = ratio(float64(lockWait), float64(span))
		v.LockWaitGateShare = ratio(float64(t.lockWaitGate), float64(span))
		v.GateShare = ratio(float64(gate), float64(span))
		if v.GateShare > b.MaxGateShare {
			breaches = append(breaches, fmt.Sprintf("host gate share %.1f%% (lock wait %.1f%%), above the ceiling of %.1f%%; largest gate time in the %s phase (%s)", v.GateShare*100, v.LockWaitShare*100, b.MaxGateShare*100, topPhase, topGate.Round(time.Second)))
		}
	}
	if len(breaches) > 0 {
		v.Status, v.Reasons = StatusBreach, breaches
	} else if len(excused) > 0 {
		return leftOut(excused...)
	}
	return v
}

func BreachRun(verdicts []Verdict) []Verdict {
	var run []Verdict
	for i := len(verdicts) - 1; i >= 0; i-- {
		switch verdicts[i].Status {
		case StatusLeftOut:
		case StatusBreach:
			run = append([]Verdict{verdicts[i]}, run...)
		default:
			return run
		}
	}
	return run
}
