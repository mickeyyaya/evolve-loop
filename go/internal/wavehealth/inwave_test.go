package wavehealth

import (
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchevents"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var (
	lockKind       = dispatchevents.EventVerifySingleFlightUnavailable
	inWaveBounds   = policy.DefaultSystemFailurePolicy().Thresholds
	inWaveNow      = waveStart.Add(75 * time.Minute)
	sharedFaultRow = []int{2582, 2583, 2584}
)

func eventAt(cycle int, kind dispatchevents.EventType, sev dispatchevents.Severity, at time.Time) CycleEvent {
	return CycleEvent{Cycle: cycle, Event: dispatchevents.Event{EventType: kind, Severity: sev, Timestamp: at.Format(time.RFC3339)}}
}

func lockEvents(cycles []int, at time.Time) []CycleEvent {
	var out []CycleEvent
	for _, c := range cycles {
		out = append(out, eventAt(c, lockKind, dispatchevents.SeverityWarn, at))
	}
	return out
}

func silentStall(lane string, at time.Time) StallLine {
	return StallLine{Lane: lane, At: at, LastEvent: at.Add(-30 * time.Minute)}
}

func faultySnapshot() Snapshot {
	s := healthy()
	s.Now = inWaveNow
	s.Wave = Have(WaveFacts{Start: waveStart, Started: 8, Shipped: 0, PoolLive: Have(8)})
	s.Abnormal = Have(lockEvents(sharedFaultRow, inWaveNow.Add(-20*time.Minute)))
	s.Stalls = Have([]StallLine{silentStall("lane-b", inWaveNow.Add(-15*time.Minute)), silentStall("lane-a", inWaveNow.Add(-10*time.Minute))})
	return s
}

func TestInWaveVerdict_SameKindInThreeLanesWithTwoSilentStallsAndNoShipTrips(t *testing.T) {
	t.Parallel()
	got, ok := InWaveVerdict(faultySnapshot(), inWaveBounds)
	if !ok {
		t.Fatal("no verdict for a shared fault")
	}
	if got.Rule != RuleSharedFault || got.Kind != string(lockKind) {
		t.Errorf("verdict rule %q kind %q; want %q %q", got.Rule, got.Kind, RuleSharedFault, lockKind)
	}
	if !slices.Equal(got.Cycles, sharedFaultRow) || !slices.Equal(got.Lanes, []string{"lane-a", "lane-b"}) {
		t.Errorf("verdict cycles %v lanes %v; want %v [lane-a lane-b]", got.Cycles, got.Lanes, sharedFaultRow)
	}
	if got.Evidence == "" {
		t.Error("the verdict carries no evidence text")
	}
}

func TestInWaveVerdict_AShipClearsTheSharedFault(t *testing.T) {
	t.Parallel()
	s := faultySnapshot()
	s.Wave = Have(WaveFacts{Start: waveStart, Started: 8, Shipped: 1, PoolLive: Have(8)})
	if got, ok := InWaveVerdict(s, inWaveBounds); ok {
		t.Fatalf("a wave with a ship tripped: %+v", got)
	}
}

func TestInWaveVerdict_TheWindowIncludesTheBoundaryAndExcludesAMinuteMore(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		age  time.Duration
		want bool
	}{{"exactly 60 minutes", 60 * time.Minute, true}, {"61 minutes", 61 * time.Minute, false}, {"a minute after now", -time.Minute, false}} {
		s := faultySnapshot()
		s.Abnormal = Have(lockEvents(sharedFaultRow, inWaveNow.Add(-c.age)))
		if _, ok := InWaveVerdict(s, inWaveBounds); ok != c.want {
			t.Errorf("%s: tripped = %v, want %v", c.name, ok, c.want)
		}
	}
}

func TestInWaveVerdict_TwoLanesInfoEventsAndForeignKindsDoNotTrip(t *testing.T) {
	t.Parallel()
	at := inWaveNow.Add(-20 * time.Minute)
	cases := map[string][]CycleEvent{
		"two lanes":          lockEvents(sharedFaultRow[:2], at),
		"info kind":          {eventAt(2582, lockKind, dispatchevents.SeverityInfo, at), eventAt(2583, lockKind, dispatchevents.SeverityInfo, at), eventAt(2584, lockKind, dispatchevents.SeverityInfo, at)},
		"three kinds":        {eventAt(2582, "a", dispatchevents.SeverityWarn, at), eventAt(2583, "b", dispatchevents.SeverityWarn, at), eventAt(2584, "c", dispatchevents.SeverityWarn, at)},
		"one lane repeating": append(lockEvents(sharedFaultRow[:1], at), lockEvents(sharedFaultRow[:1], at.Add(time.Minute))...),
	}
	for name, events := range cases {
		s := faultySnapshot()
		s.Abnormal = Have(events)
		if got, ok := InWaveVerdict(s, inWaveBounds); ok {
			t.Errorf("%s tripped: %+v", name, got)
		}
	}
}

func TestInWaveVerdict_ARecoveredStallDoesNotCorroborateButALaterRecoveryDoes(t *testing.T) {
	t.Parallel()
	stallAt := inWaveNow.Add(-10 * time.Minute)
	s := faultySnapshot()
	s.Stalls = Have([]StallLine{
		silentStall("lane-a", inWaveNow.Add(-15*time.Minute)),
		{Lane: "lane-b", At: stallAt, LastEvent: stallAt.Add(time.Minute)},
	})
	if got, ok := InWaveVerdict(s, inWaveBounds); ok {
		t.Fatalf("a recovered stall corroborated the fault: %+v", got)
	}
	s.Stalls = Have([]StallLine{
		silentStall("lane-a", inWaveNow.Add(-15*time.Minute)),
		{Lane: "lane-b", At: stallAt, LastEvent: inWaveNow.Add(time.Minute)},
	})
	if _, ok := InWaveVerdict(s, inWaveBounds); !ok {
		t.Fatal("a lane that speaks only after now was counted as recovered")
	}
}

func TestInWaveVerdict_AStallOutsideTheWindowDoesNotCount(t *testing.T) {
	t.Parallel()
	s := faultySnapshot()
	s.Stalls = Have([]StallLine{silentStall("lane-a", inWaveNow.Add(-10*time.Minute)), silentStall("lane-b", inWaveNow.Add(-61*time.Minute))})
	if got, ok := InWaveVerdict(s, inWaveBounds); ok {
		t.Fatalf("a stall older than the window counted: %+v", got)
	}
}

func TestInWaveVerdict_EventsBeforeTheWaveStartAreNotCounted(t *testing.T) {
	t.Parallel()
	s := faultySnapshot()
	s.Now = waveStart.Add(30 * time.Minute)
	s.Abnormal = Have(lockEvents(sharedFaultRow, waveStart.Add(-10*time.Minute)))
	s.Stalls = Have([]StallLine{silentStall("lane-a", waveStart.Add(20*time.Minute)), silentStall("lane-b", waveStart.Add(25*time.Minute))})
	if got, ok := InWaveVerdict(s, inWaveBounds); ok {
		t.Fatalf("events of an earlier wave counted: %+v", got)
	}
}

func TestInWaveVerdict_AMissingReadingNeverTrips(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(*Snapshot){
		"abnormal unknown": func(s *Snapshot) { s.Abnormal = Known[[]CycleEvent]{} },
		"stalls unknown":   func(s *Snapshot) { s.Stalls = Known[[]StallLine]{} },
		"wave unknown":     func(s *Snapshot) { s.Wave = Known[WaveFacts]{} },
	} {
		s := faultySnapshot()
		mutate(&s)
		if got, ok := InWaveVerdict(s, inWaveBounds); ok {
			t.Errorf("%s tripped: %+v", name, got)
		}
	}
}

func TestInWaveVerdict_TheKindThatMeetsTheLaneBoundIsNamed(t *testing.T) {
	t.Parallel()
	at := inWaveNow.Add(-20 * time.Minute)
	s := faultySnapshot()
	noise := []CycleEvent{eventAt(2590, "zz-noise", dispatchevents.SeverityWarn, at), eventAt(2590, "zz-noise", dispatchevents.SeverityWarn, at), eventAt(2590, "zz-noise", dispatchevents.SeverityWarn, at)}
	s.Abnormal = Have(append(noise, lockEvents(sharedFaultRow, at)...))
	got, ok := InWaveVerdict(s, inWaveBounds)
	if !ok || got.Kind != string(lockKind) {
		t.Fatalf("verdict %+v ok=%v; want kind %s", got, ok, lockKind)
	}
}

func TestInWaveVerdict_ThresholdsComeFromThePolicyBounds(t *testing.T) {
	t.Parallel()
	s := faultySnapshot()
	tight := inWaveBounds
	tight.InWaveSharedFaultLanes = 4
	if _, ok := InWaveVerdict(s, tight); ok {
		t.Error("a lane bound of 4 tripped on 3 lanes")
	}
	tight = inWaveBounds
	tight.InWaveStallLines = 3
	if _, ok := InWaveVerdict(s, tight); ok {
		t.Error("a stall bound of 3 tripped on 2 stalls")
	}
	tight = inWaveBounds
	tight.InWaveWindowMinutes = 10
	if _, ok := InWaveVerdict(s, tight); ok {
		t.Error("a 10 minute window tripped on 20 minute old events")
	}
}

func noShipSnapshot(age time.Duration, live Known[int], shipped int) Snapshot {
	s := healthy()
	s.Now = waveStart.Add(age)
	s.Wave = Have(WaveFacts{Start: waveStart, Started: 8, Shipped: shipped, PoolLive: live})
	return s
}

func TestInWaveVerdict_ZeroShipsAtFourHoursWithLiveLanesTripsNoShipAge(t *testing.T) {
	t.Parallel()
	got, ok := InWaveVerdict(noShipSnapshot(240*time.Minute, Have(4), 0), inWaveBounds)
	if !ok || got.Rule != RuleNoShipAge || got.Evidence == "" {
		t.Fatalf("verdict %+v ok=%v; want rule %s with evidence", got, ok, RuleNoShipAge)
	}
}

func TestInWaveVerdict_NoShipAgeNeedsTheAgeTheLanesAndZeroShips(t *testing.T) {
	t.Parallel()
	cases := map[string]Snapshot{
		"239 minutes":   noShipSnapshot(239*time.Minute, Have(4), 0),
		"three lanes":   noShipSnapshot(240*time.Minute, Have(3), 0),
		"unknown lanes": noShipSnapshot(240*time.Minute, Known[int]{}, 0),
		"one ship":      noShipSnapshot(300*time.Minute, Have(8), 1),
	}
	for name, s := range cases {
		if got, ok := InWaveVerdict(s, inWaveBounds); ok {
			t.Errorf("%s tripped: %+v", name, got)
		}
	}
}

func TestInWaveVerdict_TheLiveLaneFloorIsTheInWaveBoundAndNotTheCheckinSetting(t *testing.T) {
	t.Parallel()
	s := noShipSnapshot(240*time.Minute, Have(3), 0)
	s.Settings.StallMinLiveLanes = 1
	if got, ok := InWaveVerdict(s, inWaveBounds); ok {
		t.Fatalf("the wave.checkin floor of 1 drove the in-wave brake: %+v", got)
	}
	low := inWaveBounds
	low.InWaveMinLiveLanes = 3
	s.Settings.StallMinLiveLanes = 99
	if _, ok := InWaveVerdict(s, low); !ok {
		t.Fatal("the in-wave floor of 3 did not trip on 3 live lanes")
	}
}

func TestStallLine_SilentAtIsFalseOnlyForARecoveryAtOrBeforeNow(t *testing.T) {
	t.Parallel()
	at := waveStart.Add(time.Hour)
	for _, c := range []struct {
		name string
		last time.Time
		now  time.Time
		want bool
	}{
		{"no event known", time.Time{}, at.Add(time.Minute), true},
		{"event before the stall", at.Add(-time.Minute), at.Add(time.Minute), true},
		{"event at the stall time", at, at.Add(time.Minute), true},
		{"recovered before now", at.Add(time.Minute), at.Add(2 * time.Minute), false},
		{"recovered exactly at now", at.Add(time.Minute), at.Add(time.Minute), false},
		{"recovery after now", at.Add(3 * time.Minute), at.Add(2 * time.Minute), true},
	} {
		if got := (StallLine{At: at, LastEvent: c.last}).SilentAt(c.now); got != c.want {
			t.Errorf("%s: SilentAt = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInWaveVerdict_AndStepA5AgreeOnWhichStallLinesAreSilent(t *testing.T) {
	t.Parallel()
	at := waveStart.Add(20 * time.Minute)
	now := waveStart.Add(30 * time.Minute)
	lines := []StallLine{
		{Lane: "silent", At: at},
		{Lane: "recovered", At: at, LastEvent: at.Add(time.Minute)},
		{Lane: "later", At: at, LastEvent: now.Add(time.Minute)},
	}
	s := faultySnapshot()
	s.Now = now
	s.Stalls = Have(lines)
	want := laneNames(stillSilent(stallsInWave(s), now))
	got := silentLanesIn(s, time.Hour)
	if len(want) != 2 || !slices.Equal(got, []string{"later", "silent"}) || !slices.Equal(want, []string{"silent", "later"}) {
		t.Fatalf("A5 silent lanes %v, in-wave silent lanes %v; want the same two lanes, silent and later", want, got)
	}
}

func TestInWaveVerdict_TheSharedFaultNamesTheCauseBeforeTheAgeRule(t *testing.T) {
	t.Parallel()
	s := faultySnapshot()
	s.Now = waveStart.Add(5 * time.Hour)
	s.Abnormal = Have(lockEvents(sharedFaultRow, s.Now.Add(-20*time.Minute)))
	s.Stalls = Have([]StallLine{silentStall("lane-a", s.Now.Add(-15*time.Minute)), silentStall("lane-b", s.Now.Add(-10*time.Minute))})
	if got, ok := InWaveVerdict(s, inWaveBounds); !ok || got.Rule != RuleSharedFault {
		t.Fatalf("verdict %+v ok=%v; want %s first", got, ok, RuleSharedFault)
	}
}

func TestInWaveVerdict_ANoShipWaveAtAgeZeroOrBeforeStartNeverTrips(t *testing.T) {
	t.Parallel()
	s := noShipSnapshot(-time.Hour, Have(8), 0)
	if got, ok := InWaveVerdict(s, inWaveBounds); ok {
		t.Fatalf("a wave that has not started tripped: %+v", got)
	}
}
