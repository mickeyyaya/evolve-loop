package lanetime

import (
	"testing"
	"time"
)

var quietPoolStart = time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)

func oneFullPoolSample() []Sample {
	return []Sample{{At: quietPoolStart, Live: 10, Target: 10}}
}

func TestSlotUse_AnOpenWindowEndsAtNowNotAtTheLastSample(t *testing.T) {
	now := quietPoolStart.Add(2 * time.Hour)

	got := SlotUse(oneFullPoolSample(), time.Time{}, time.Time{}, now)

	want := Slots{Window: 2 * time.Hour, UsedSlotHours: 20, CapacitySlotHours: 20, AvgLive: 10, Utilization: 1}
	if got != want {
		t.Errorf("slots = %+v, want %+v", got, want)
	}
}

func TestSlotUse_AnOpenWindowHoldsEveryLiveSampleUntilNow(t *testing.T) {
	samples := []Sample{
		{At: quietPoolStart, Live: 10, Target: 10},
		{At: quietPoolStart.Add(time.Hour), Live: 4, Target: 10},
	}
	now := quietPoolStart.Add(3 * time.Hour)

	got := SlotUse(samples, time.Time{}, time.Time{}, now)

	want := Slots{Window: 3 * time.Hour, UsedSlotHours: 10 + 4*2, CapacitySlotHours: 30, AvgLive: 6, Utilization: 0.6}
	if got != want {
		t.Errorf("slots = %+v, want %+v", got, want)
	}
}

func TestSlotUse_AnEndedWaveKeepsItsWindowEndWhateverNowIs(t *testing.T) {
	ended := quietPoolStart.Add(time.Hour)
	now := quietPoolStart.Add(9 * time.Hour)

	got := SlotUse(oneFullPoolSample(), time.Time{}, ended, now)

	want := Slots{Window: time.Hour, UsedSlotHours: 10, CapacitySlotHours: 10, AvgLive: 10, Utilization: 1}
	if got != want {
		t.Errorf("slots = %+v, want %+v", got, want)
	}
}

func TestSlotUse_ANowBeforeTheLastSampleNeverShrinksTheWindow(t *testing.T) {
	samples := []Sample{
		{At: quietPoolStart, Live: 10, Target: 10},
		{At: quietPoolStart.Add(time.Hour), Live: 10, Target: 10},
	}

	got := SlotUse(samples, time.Time{}, time.Time{}, quietPoolStart.Add(30*time.Minute))

	if got.Window != time.Hour {
		t.Errorf("window = %s, want 1h: the last sample is the floor of the window end", got.Window)
	}
}

func TestSlotUse_AZeroNowKeepsTheLastSampleAsTheWindowEnd(t *testing.T) {
	samples := []Sample{
		{At: quietPoolStart, Live: 10, Target: 10},
		{At: quietPoolStart.Add(time.Hour), Live: 10, Target: 10},
	}

	got := SlotUse(samples, time.Time{}, time.Time{}, time.Time{})

	if got.Window != time.Hour || got.UsedSlotHours != 10 {
		t.Errorf("slots = %+v, want a 1h window and 10 used slot-hours", got)
	}
}
