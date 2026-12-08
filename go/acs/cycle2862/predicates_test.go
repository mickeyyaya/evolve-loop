//go:build acs

package cycle2862

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const backgroundShips = 11

var (
	wave200Start    = time.Date(2026, 12, 6, 13, 20, 0, 0, time.UTC)
	wave200LastShip = time.Date(2026, 12, 7, 16, 41, 0, 0, time.UTC)
	wave200LoopEnd  = time.Date(2026, 12, 7, 21, 20, 0, 0, time.UTC)
	eveningOfWave   = time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
)

func a2Of(t *testing.T, s wavehealth.Snapshot) wavehealth.Step {
	t.Helper()
	for _, step := range wavehealth.Evaluate(s).Steps {
		if step.ID == "A2" {
			return step
		}
	}
	t.Fatal("the report has no step A2")
	return wavehealth.Step{}
}

type tier int

const (
	tierNone tier = iota
	tierStall
	tierBrake
)

func tierOf(reading string) tier {
	switch {
	case strings.Contains(reading, "BRAKE"):
		return tierBrake
	case strings.Contains(reading, "STALL"):
		return tierStall
	}
	return tierNone
}

func snapshotOf(now time.Time, facts wavehealth.WaveFacts) wavehealth.Snapshot {
	return wavehealth.Snapshot{
		Now:      now,
		Settings: policy.Policy{}.WaveCheckinSettings(),
		Loop:     wavehealth.Have(wavehealth.LoopState{Running: true}),
		Wave:     wavehealth.Have(facts),
	}
}

func droughtFacts(now time.Time, shipAges []time.Duration, live int) wavehealth.WaveFacts {
	oldest := time.Duration(0)
	for _, age := range shipAges {
		oldest = max(oldest, age)
	}
	ships := make([]time.Time, 0, len(shipAges)+backgroundShips)
	for _, age := range shipAges {
		ships = append(ships, now.Add(-age))
	}
	for i := 1; i <= backgroundShips; i++ {
		ships = append(ships, now.Add(-oldest-time.Duration(i)*time.Hour))
	}
	return wavehealth.WaveFacts{
		Start:     now.Add(-24 * time.Hour),
		Started:   len(ships) + 1,
		Shipped:   len(ships),
		PoolLive:  wavehealth.Have(live),
		ShipTimes: wavehealth.Have(ships),
	}
}

func wave200Facts() wavehealth.WaveFacts {
	start, last := wave200Start, wave200LastShip
	ships := make([]time.Time, 0, 30)
	spacing := last.Sub(start) / 30
	for i := 1; i < 30; i++ {
		ships = append(ships, start.Add(time.Duration(i)*spacing))
	}
	ships = append(ships, last)
	return wavehealth.WaveFacts{Start: start, Started: 33, Shipped: 30, PoolLive: wavehealth.Have(8), ShipTimes: wavehealth.Have(ships)}
}

func TestC2862_001_TheDroughtAndWindowKeysHaveTypedDefaultsAndOverrides(t *testing.T) {
	defaults := policy.Policy{}.WaveCheckinSettings()
	if defaults.DroughtMinutes != 90 || defaults.WindowMinutes != 120 {
		t.Errorf("defaults drought/window = %d/%d, want 90/120", defaults.DroughtMinutes, defaults.WindowMinutes)
	}

	var block policy.WaveCheckinPolicy
	if err := json.Unmarshal([]byte(`{"drought_minutes":45,"window_minutes":60}`), &block); err != nil {
		t.Fatalf("the block must accept drought_minutes and window_minutes: %v", err)
	}
	set := policy.Policy{Wave: &policy.WavePolicy{Checkin: &block}}.WaveCheckinSettings()
	if set.DroughtMinutes != 45 || set.WindowMinutes != 60 {
		t.Errorf("overrides drought/window = %d/%d, want 45/60", set.DroughtMinutes, set.WindowMinutes)
	}

	var bad policy.WaveCheckinPolicy
	if err := json.Unmarshal([]byte(`{"drought_minutes":0,"window_minutes":-5}`), &bad); err != nil {
		t.Fatal(err)
	}
	fallback := policy.Policy{Wave: &policy.WavePolicy{Checkin: &bad}}.WaveCheckinSettings()
	if fallback.DroughtMinutes != 90 || fallback.WindowMinutes != 120 {
		t.Errorf("non-positive values must fall back to 90/120, got %d/%d", fallback.DroughtMinutes, fallback.WindowMinutes)
	}
}

func TestC2862_002_NoShipForTheDroughtIsAStallAndTwiceTheDroughtIsABrake(t *testing.T) {
	now := eveningOfWave
	cases := []struct {
		name      string
		sinceShip time.Duration
		want      tier
	}{
		{"89 minutes is no drought", 89 * time.Minute, tierNone},
		{"90 minutes is a STALL", 90 * time.Minute, tierStall},
		{"179 minutes is still only a STALL", 179 * time.Minute, tierStall},
		{"180 minutes is a BRAKE", 180 * time.Minute, tierBrake},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			step := a2Of(t, snapshotOf(now, droughtFacts(now, []time.Duration{c.sinceShip, 5 * time.Hour}, 2)))
			if got := tierOf(step.Reading); got != c.want {
				t.Errorf("reading %q has tier %d, want %d", step.Reading, got, c.want)
			}
			if c.want != tierNone && step.Result != wavehealth.ResultBrake {
				t.Errorf("a %d-minute drought must give result %s, got %s", int(c.sinceShip.Minutes()), wavehealth.ResultBrake, step.Result)
			}
			if c.want == tierNone && step.Result != wavehealth.ResultOK {
				t.Errorf("a ship inside the drought must give result OK, got %s: %q", step.Result, step.Reading)
			}
		})
	}
}

func TestC2862_003_TheDroughtThresholdFollowsThePolicyKey(t *testing.T) {
	now := eveningOfWave
	facts := droughtFacts(now, []time.Duration{40 * time.Minute, 5 * time.Hour}, 2)

	loose := a2Of(t, snapshotOf(now, facts))
	if tierOf(loose.Reading) != tierNone {
		t.Errorf("40 min is under the default drought of 90: %q", loose.Reading)
	}

	tight := snapshotOf(now, facts)
	tight.Settings.DroughtMinutes = 30
	step := a2Of(t, tight)
	if tierOf(step.Reading) != tierStall {
		t.Errorf("drought_minutes 30 must make 40 min a STALL and not yet a BRAKE: %q", step.Reading)
	}

	tight.Settings.DroughtMinutes = 20
	if step := a2Of(t, tight); tierOf(step.Reading) != tierBrake {
		t.Errorf("drought_minutes 20 must make 40 min a BRAKE: %q", step.Reading)
	}
}

func TestC2862_004_ADroughtNeedsALiveLaneOrAdmissibleSupply(t *testing.T) {
	now := eveningOfWave
	long := []time.Duration{120 * time.Minute, 8 * time.Hour}
	idle := wavehealth.SupplyFacts{Admissible: 0, IdleCause: "waiting_cell"}
	work := wavehealth.SupplyFacts{Admissible: 2, IdleCause: ""}

	cases := []struct {
		name      string
		live      int
		supply    wavehealth.Known[wavehealth.SupplyFacts]
		wantStall bool
	}{
		{"one live lane and no supply record", 1, wavehealth.Known[wavehealth.SupplyFacts]{}, true},
		{"one live lane and no admissible item", 1, wavehealth.Have(idle), true},
		{"no live lane and an admissible item", 0, wavehealth.Have(work), true},
		{"no live lane and no admissible item", 0, wavehealth.Have(idle), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			facts := droughtFacts(now, long, c.live)
			facts.Supply = c.supply
			step := a2Of(t, snapshotOf(now, facts))
			if got := tierOf(step.Reading) == tierStall; got != c.wantStall {
				t.Errorf("STALL=%v, want %v: %+v", got, c.wantStall, step)
			}
			if !c.wantStall && step.Result == wavehealth.ResultBrake {
				t.Errorf("a wave with nothing live and nothing admissible must not brake on the drought: %+v", step)
			}
		})
	}
}

func TestC2862_005_TheCumulativeRateStaysASecondReading(t *testing.T) {
	now := eveningOfWave

	slow := droughtFacts(now, nil, 8)
	slow.Start = now.Add(-10 * time.Hour)
	slow.Shipped = 1
	slow.ShipTimes = wavehealth.Have([]time.Time{now.Add(-10 * time.Minute)})
	step := a2Of(t, snapshotOf(now, slow))
	if step.Result != wavehealth.ResultBrake || !strings.Contains(step.Reading, "SLOW") {
		t.Errorf("one ship in 10 h with a ship 10 min ago must stay SLOW on the cumulative rate: %+v", step)
	}

	recent := droughtFacts(now, []time.Duration{10 * time.Minute, 20 * time.Minute, 30 * time.Minute, 40 * time.Minute, 50 * time.Minute, 60 * time.Minute, 70 * time.Minute, 80 * time.Minute, 90 * time.Minute, 100 * time.Minute, 110 * time.Minute, 115 * time.Minute}, 8)
	healthy := a2Of(t, snapshotOf(now, recent))
	if healthy.Result != wavehealth.ResultOK || !strings.Contains(healthy.Reading, "ships/h") {
		t.Errorf("a wave with recent ships must stay OK and still print the cumulative ships/h: %+v", healthy)
	}

	stalled := a2Of(t, snapshotOf(now, droughtFacts(now, []time.Duration{200 * time.Minute, 300 * time.Minute, 400 * time.Minute, 500 * time.Minute, 550 * time.Minute, 580 * time.Minute, 590 * time.Minute}, 8)))
	if !strings.Contains(stalled.Reading, "ships/h") {
		t.Errorf("a drought reading must keep the cumulative ships/h reading: %q", stalled.Reading)
	}
}

func TestC2862_006_TheReplayOfWave200StallsBy1811ZAndBrakesBy1941Z(t *testing.T) {
	cases := []struct {
		at   time.Time
		want tier
	}{
		{time.Date(2026, 12, 7, 17, 0, 0, 0, time.UTC), tierNone},
		{time.Date(2026, 12, 7, 18, 10, 0, 0, time.UTC), tierNone},
		{time.Date(2026, 12, 7, 18, 11, 0, 0, time.UTC), tierStall},
		{time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC), tierStall},
		{time.Date(2026, 12, 7, 19, 40, 0, 0, time.UTC), tierStall},
		{time.Date(2026, 12, 7, 19, 41, 0, 0, time.UTC), tierBrake},
		{wave200LoopEnd, tierBrake},
	}
	for _, c := range cases {
		t.Run(c.at.Format(time.RFC3339), func(t *testing.T) {
			now := c.at
			step := a2Of(t, snapshotOf(now, wave200Facts()))
			if got := tierOf(step.Reading); got != c.want {
				t.Errorf("at %s the reading %q has tier %d, want %d", c.at.Format(time.RFC3339), step.Reading, got, c.want)
			}
			if c.want != tierNone && step.Result != wavehealth.ResultBrake {
				t.Errorf("at %s the result is %s, want %s", c.at.Format(time.RFC3339), step.Result, wavehealth.ResultBrake)
			}
			if c.want == tierNone && step.Result != wavehealth.ResultOK {
				t.Errorf("at %s the result is %s, want OK", c.at.Format(time.RFC3339), step.Result)
			}
		})
	}
}

func TestC2862_007_TheReadingNamesTheMinutesSinceTheLastShipAndTheShipsInTheWindow(t *testing.T) {
	now := eveningOfWave
	facts := droughtFacts(now, []time.Duration{45 * time.Minute, 100 * time.Minute, 300 * time.Minute}, 8)

	wide := a2Of(t, snapshotOf(now, facts))
	for _, want := range []string{"last ship 45m0s ago", "2 in the last 2h0m0s"} {
		if !strings.Contains(wide.Reading, want) {
			t.Errorf("the reading lacks %q: %q", want, wide.Reading)
		}
	}

	narrow := snapshotOf(now, facts)
	narrow.Settings.WindowMinutes = 60
	if got := a2Of(t, narrow).Reading; !strings.Contains(got, "1 in the last 1h0m0s") {
		t.Errorf("window_minutes 60 must count only the ship 45 min ago: %q", got)
	}
}

func TestC2862_008_ADroughtReadingNamesTheIdleCauseOfTheWaveSupply(t *testing.T) {
	now := eveningOfWave
	cause := "waiting_cell: 4 of 5 items wait for a file cell"

	stall := droughtFacts(now, []time.Duration{100 * time.Minute, 5 * time.Hour}, 2)
	stall.Supply = wavehealth.Have(wavehealth.SupplyFacts{Admissible: 0, IdleCause: cause})
	if got := a2Of(t, snapshotOf(now, stall)).Reading; !strings.Contains(got, cause) {
		t.Errorf("the STALL reading must carry the idle cause %q: %q", cause, got)
	}

	brake := droughtFacts(now, []time.Duration{200 * time.Minute, 5 * time.Hour}, 2)
	brake.Supply = wavehealth.Have(wavehealth.SupplyFacts{Admissible: 0, IdleCause: cause})
	if got := a2Of(t, snapshotOf(now, brake)).Reading; !strings.Contains(got, cause) {
		t.Errorf("the BRAKE reading must carry the idle cause %q: %q", cause, got)
	}

	other := droughtFacts(now, []time.Duration{100 * time.Minute, 5 * time.Hour}, 2)
	other.Supply = wavehealth.Have(wavehealth.SupplyFacts{Admissible: 0, IdleCause: "console_protected: every item needs a protected path"})
	if got := a2Of(t, snapshotOf(now, other)).Reading; strings.Contains(got, cause) || !strings.Contains(got, "console_protected") {
		t.Errorf("the reading must carry the cause of its own supply record: %q", got)
	}
}

func requireCmdTestsPass(t *testing.T, names ...string) {
	t.Helper()
	args := []string{"test", "-v", "-count=1", "-run", "^(" + strings.Join(names, "|") + ")$", "./cmd/evolve"}
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	if code != 0 {
		t.Fatalf("RED: go %v exited %d\n%s", args, code, acsassert.OutputTail(stdout+stderr, 30))
	}
	for _, name := range names {
		if !strings.Contains(stdout, "--- PASS: "+name) {
			t.Fatalf("RED: %s never ran to PASS\n%s", name, acsassert.OutputTail(stdout+stderr, 30))
		}
	}
}

func TestC2862_009_TheCheckinVerbFillsTheShipTimesAndTheSupplyFromThePlane(t *testing.T) {
	requireCmdTestsPass(t,
		"TestWaveCheckin_A2DroughtIsReadFromTheShipJournalOfTheWave",
		"TestWaveCheckin_A2DroughtNamesTheIdleCauseOfTheWaveSupply",
		"TestWaveCheckin_A2DroughtWithoutAWaveSupplyRecordStillStalls",
	)
}
