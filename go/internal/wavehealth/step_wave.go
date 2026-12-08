package wavehealth

import (
	"fmt"
	"time"
)

const brakeAction = "run the BRAKE procedure of the SOP; never kill the loop"

func waveStep(s Snapshot) Step {
	c := s.Settings
	threshold := fmt.Sprintf("age %dm and %d live lanes: 0 ships is STALL; under %.2f ships/h is SLOW; no ship for %dm is STALL, for %dm is BRAKE", c.StallMinAgeMinutes, c.StallMinLiveLanes, c.MinShipsPerHour, c.DroughtMinutes, 2*c.DroughtMinutes)
	if !s.Wave.Known {
		return notGathered("A2", threshold)
	}
	w := s.Wave.Value
	age := max(s.Now.Sub(w.Start), 0).Truncate(time.Minute)
	rate := shipRate(w.Shipped, s.Now.Sub(w.Start))
	st := Step{ID: "A2", Threshold: threshold, Result: ResultOK}
	reading := fmt.Sprintf("age %s, ships %d of %d, live %s, %.2f ships/h", age, w.Shipped, w.Started, liveText(w.PoolLive), rate)
	minAge := time.Duration(c.StallMinAgeMinutes) * time.Minute
	drought := droughtOf(s, w)
	if drought.known {
		reading += "; " + drought.reading
	}
	switch {
	case drought.tier != "":
		st.Reading, st.Result, st.Action = reading+"; "+drought.tier+drought.cause, ResultBrake, brakeAction
	case age < minAge:
		st.Reading = fmt.Sprintf("%s; age under %s", reading, minAge)
	case !w.PoolLive.Known:
		st.Reading, st.Result, st.Action = reading+"; no pool signal", ResultGap, "read evolve wave status and the loop signals"
	case w.PoolLive.Value < c.StallMinLiveLanes:
		st.Reading = fmt.Sprintf("%s; live lanes %d under %d", reading, w.PoolLive.Value, c.StallMinLiveLanes)
	case w.Shipped == 0:
		st.Reading, st.Result, st.Action = reading+"; STALL", ResultBrake, brakeAction
	case rate < c.MinShipsPerHour:
		st.Reading, st.Result, st.Action = fmt.Sprintf("%s; SLOW, under %.2f", reading, c.MinShipsPerHour), ResultBrake, brakeAction
	default:
		st.Reading = reading
	}
	return st
}

func shipRate(ships int, age time.Duration) float64 {
	if age <= 0 {
		return 0
	}
	return float64(ships) / age.Hours()
}

func liveText(live Known[int]) string {
	if !live.Known {
		return "unknown"
	}
	return fmt.Sprint(live.Value)
}

type drought struct {
	known   bool
	reading string
	tier    string
	cause   string
}

func droughtOf(s Snapshot, w WaveFacts) drought {
	if !w.ShipTimes.Known {
		return drought{}
	}
	c := s.Settings
	last := w.Start
	window := time.Duration(c.WindowMinutes) * time.Minute
	inWindow := 0
	for _, at := range w.ShipTimes.Value {
		if at.After(last) {
			last = at
		}
		if s.Now.Sub(at) <= window {
			inWindow++
		}
	}
	since := max(s.Now.Sub(last), 0).Truncate(time.Minute)
	d := drought{known: true, reading: fmt.Sprintf("last ship %s ago, %d in the last %s", since, inWindow, window)}
	if len(w.ShipTimes.Value) == 0 {
		d.reading = fmt.Sprintf("no ship yet, %s since the wave start, 0 in the last %s", since, window)
	}
	limit := time.Duration(c.DroughtMinutes) * time.Minute
	switch {
	case !hasWork(w) || since < limit:
		return d
	case since >= 2*limit:
		d.tier = "BRAKE"
	default:
		d.tier = "STALL"
	}
	if w.Supply.Known && w.Supply.Value.IdleCause != "" {
		d.cause = "; idle cause " + w.Supply.Value.IdleCause
	}
	return d
}

func hasWork(w WaveFacts) bool {
	return (w.PoolLive.Known && w.PoolLive.Value > 0) || (w.Supply.Known && w.Supply.Value.Admissible > 0)
}
