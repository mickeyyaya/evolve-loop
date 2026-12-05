package main

import (
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func laneWaitsOf(read wave.WaveRead) wavehealth.Known[[]wavehealth.LaneWait] {
	if streamUnreadable(read.Failures) {
		return wavehealth.Known[[]wavehealth.LaneWait]{}
	}
	out := []wavehealth.LaneWait{}
	for _, c := range read.Cycles {
		if c.ShipWait.Beaten() {
			out = append(out, laneWaitOf(c))
		}
	}
	return wavehealth.Have(out)
}

func streamUnreadable(failures []wave.ReadFailure) bool {
	for _, f := range failures {
		if filepath.Base(f.Path) == signalcenter.StreamFileName {
			return true
		}
	}
	return false
}

func laneWaitOf(c wave.Cycle) wavehealth.LaneWait {
	w := c.ShipWait
	return wavehealth.LaneWait{
		Lane: c.Todo, LastBeat: w.LastBeat, LastActive: w.LastActive, Beat: w.Beat, Wait: w.Wait,
		Position: w.Position, QueueLen: w.QueueLen, OwnerPID: w.OwnerPID,
	}
}
