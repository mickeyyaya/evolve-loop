package lanetime

import (
	"strings"
	"testing"
	"time"
)

type causePhase struct {
	name         string
	minutes      int
	modelMinutes int
	lockWait     time.Duration
}

func causeWave(phases ...causePhase) WaveInput {
	start := at("10:00")
	cycle := Cycle{ID: 1}
	cursor := start
	for _, p := range phases {
		end := cursor.Add(time.Duration(p.minutes) * time.Minute)
		cycle.Spans = append(cycle.Spans, Span{Phase: p.name, Start: cursor, End: end, Verdict: "PASS"})
		cycle.Calls = append(cycle.Calls, Call{Phase: p.name, Start: cursor, End: cursor.Add(time.Duration(p.modelMinutes) * time.Minute)})
		if p.lockWait > 0 {
			cycle.LockWaits = append(cycle.LockWaits, LockWait{At: cursor.Add(time.Minute), Wait: p.lockWait})
		}
		cursor = end
	}
	return WaveInput{
		Number: 1, PID: 7, Start: start, End: at("23:00"),
		Samples: []Sample{{At: start, Live: 4, Target: 4, PID: 7}},
		Cycles:  []Cycle{cycle},
	}
}

func reasonText(v Verdict) string { return strings.Join(v.Reasons, " | ") }

func TestCheck_ABreachNamesTheBuildPhaseWhenBuildHostGatesDominate(t *testing.T) {
	got := Check(causeWave(
		causePhase{name: "build", minutes: 100, modelMinutes: 30},
		causePhase{name: "audit", minutes: 20, modelMinutes: 18},
	), checkBounds)
	if got.Status != StatusBreach {
		t.Fatalf("status %q, want breach", got.Status)
	}
	text := reasonText(got)
	if !strings.Contains(text, "build") || strings.Contains(text, "audit") {
		t.Errorf("reasons %q, want the build phase named as the largest gate and the audit phase absent", text)
	}
}

func TestCheck_TheNamedGatePhaseIsJudgedAfterTheLockWaitIsTakenOut(t *testing.T) {
	got := Check(causeWave(
		causePhase{name: "build", minutes: 70, modelMinutes: 10, lockWait: 55 * time.Minute},
		causePhase{name: "audit", minutes: 40, modelMinutes: 10},
	), checkBounds)
	if got.Status != StatusBreach {
		t.Fatalf("status %q, want breach at 35 gate minutes of 110", got.Status)
	}
	text := reasonText(got)
	if !strings.Contains(text, "audit") || strings.Contains(text, "build") {
		t.Errorf("reasons %q, want audit named (30 net gate minutes) and build absent (5 net gate minutes after 55 minutes of lock wait)", text)
	}
}

func TestCheck_AWaveWithinTheCeilingNamesNoGatePhase(t *testing.T) {
	got := Check(causeWave(
		causePhase{name: "build", minutes: 100, modelMinutes: 90},
		causePhase{name: "audit", minutes: 20, modelMinutes: 18},
	), checkBounds)
	if got.Status != StatusOK || len(got.Reasons) != 0 {
		t.Errorf("status %q reasons %q, want ok with no reason", got.Status, got.Reasons)
	}
}

func TestCheck_TheGateRuleStillBreachesWhileTheCauseIsNamed(t *testing.T) {
	got := Check(causeWave(
		causePhase{name: "build", minutes: 100, modelMinutes: 30},
	), checkBounds)
	if got.Status != StatusBreach || got.GateShare != 0.7 {
		t.Errorf("status %q gate_share %v, want a breach at 0.7", got.Status, got.GateShare)
	}
}
