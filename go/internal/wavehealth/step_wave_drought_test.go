package wavehealth

import (
	"strings"
	"testing"
	"time"
)

func droughtSnapshot(now time.Time, ships []time.Time, live int, supply Known[SupplyFacts]) Snapshot {
	s := healthy()
	s.Now = now
	s.Wave = Have(WaveFacts{Start: waveStart, Started: 8, Shipped: len(ships), PoolLive: Have(live), ShipTimes: Have(ships), Supply: supply})
	return s
}

func TestDroughtOf_TiersFollowTheLimit(t *testing.T) {
	t.Parallel()
	last := waveStart.Add(time.Hour)
	ships := []time.Time{last}
	cases := []struct {
		name string
		gap  time.Duration
		tier string
	}{
		{"under the limit", 89 * time.Minute, ""},
		{"at the limit", 90 * time.Minute, "STALL"},
		{"under twice the limit", 179 * time.Minute, "STALL"},
		{"at twice the limit", 180 * time.Minute, "BRAKE"},
	}
	for _, tc := range cases {
		s := droughtSnapshot(last.Add(tc.gap), ships, 2, Known[SupplyFacts]{})
		got := droughtOf(s, s.Wave.Value)
		if !got.known || got.tier != tc.tier {
			t.Errorf("%s: want known tier %q, got %+v", tc.name, tc.tier, got)
		}
	}
}

func TestDroughtOf_UnknownShipTimesIsNotKnown(t *testing.T) {
	t.Parallel()
	s := healthy()
	if got := droughtOf(s, s.Wave.Value); got.known || got.tier != "" {
		t.Errorf("no ship journal must give no drought reading: %+v", got)
	}
}

func TestDroughtOf_NoShipCountsFromTheWaveStart(t *testing.T) {
	t.Parallel()
	s := droughtSnapshot(waveStart.Add(100*time.Minute), []time.Time{}, 1, Known[SupplyFacts]{})
	got := droughtOf(s, s.Wave.Value)
	if got.tier != "STALL" || !strings.Contains(got.reading, "no ship yet") {
		t.Errorf("a wave with no ship must count the drought from its start: %+v", got)
	}
}

func TestDroughtOf_CountsTheShipsOfTheWindow(t *testing.T) {
	t.Parallel()
	now := waveStart.Add(5 * time.Hour)
	ships := []time.Time{now.Add(-4 * time.Hour), now.Add(-30 * time.Minute), now.Add(-10 * time.Minute)}
	s := droughtSnapshot(now, ships, 2, Known[SupplyFacts]{})
	got := droughtOf(s, s.Wave.Value)
	if got.tier != "" || !strings.Contains(got.reading, "last ship 10m0s ago, 2 in the last 2h0m0s") {
		t.Errorf("the reading must carry the minutes since the last ship and the window count: %+v", got)
	}
}

func TestDroughtOf_NamesTheIdleCause(t *testing.T) {
	t.Parallel()
	ships := []time.Time{waveStart.Add(time.Hour)}
	now := waveStart.Add(4 * time.Hour)
	held := droughtSnapshot(now, ships, 0, Have(SupplyFacts{Admissible: 1, IdleCause: "waiting-cell: 4 of 5 items"}))
	if got := droughtOf(held, held.Wave.Value); got.tier == "" || !strings.Contains(got.cause, "waiting-cell") {
		t.Errorf("admissible supply with an idle cause must name it: %+v", got)
	}
	plain := droughtSnapshot(now, ships, 1, Have(SupplyFacts{}))
	if got := droughtOf(plain, plain.Wave.Value); got.tier == "" || got.cause != "" {
		t.Errorf("an empty idle cause must add nothing: %+v", got)
	}
}

func TestHasWork(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		w    WaveFacts
		want bool
	}{
		{"nothing known", WaveFacts{}, false},
		{"live lane", WaveFacts{PoolLive: Have(1)}, true},
		{"no live lane", WaveFacts{PoolLive: Have(0)}, false},
		{"admissible supply", WaveFacts{PoolLive: Have(0), Supply: Have(SupplyFacts{Admissible: 2})}, true},
		{"held supply", WaveFacts{Supply: Have(SupplyFacts{IdleCause: "x"})}, false},
	}
	for _, tc := range cases {
		if got := hasWork(tc.w); got != tc.want {
			t.Errorf("%s: want %v, got %v", tc.name, tc.want, got)
		}
	}
}

func TestWaveStep_DroughtTiersBrake(t *testing.T) {
	t.Parallel()
	ships := []time.Time{waveStart.Add(time.Hour)}
	s := droughtSnapshot(waveStart.Add(4*time.Hour), ships, 2, Known[SupplyFacts]{})
	got := waveStep(s)
	if got.Result != ResultBrake || !strings.Contains(got.Reading, "BRAKE") {
		t.Errorf("180 min with a live lane must BRAKE: %+v", got)
	}
}

func TestSupplyFactsIsNamedByTheSupplyReading(t *testing.T) {
	t.Parallel()
	facts := SupplyFacts{Admissible: 3, IdleCause: "waiting-cell: 2 of 5 items"}
	if got := Have(facts); !got.Known || got.Value.Admissible != 3 || got.Value.IdleCause == "" {
		t.Errorf("SupplyFacts must round-trip through Have: %+v", got)
	}
}
