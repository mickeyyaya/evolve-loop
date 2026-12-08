package pipelinerates

import (
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/qualitypanel"
)

const (
	throughputOrigin = "pipelinerates.ThroughputReadings"
	throughputSource = runsSource + " + " + signalsStream
)

type WSplit struct{ FirstPass, Rework, Waste, Gaps float64 }

type Throughput struct {
	Wave, Ships, Started, Parked, SizeKnown int
	S, U, W, X                              float64
	ParkedHours, Backlog, SizeWeightedX     float64
	Split                                   WSplit
}

func ThroughputOf(flow WaveFlow, cycles []Cycle, packages map[int]float64) Throughput {
	shipped := shippedIDs(cycles)
	t := Throughput{Wave: flow.Wave}
	var work, sized float64
	var total WSplit
	for _, lc := range flow.Cycles {
		lane := lc.Lane().Hours()
		if lc.Paused {
			t.Parked++
			t.ParkedHours += lane
		} else {
			work += lane
		}
		if !shipped[lc.ID] {
			if !lc.Paused {
				t.Started++
				total.Waste += lane
			}
			continue
		}
		t.Started++
		t.Ships++
		if !lc.Paused {
			first, rework := roundHours(lc)
			total.FirstPass += first
			total.Rework += rework
			total.Gaps += lane - first - rework
		}
		if n, ok := packages[lc.ID]; ok {
			sized += n
			t.SizeKnown++
		}
	}
	t.Backlog = float64(t.Started - t.Ships)
	window := flow.Slots.Window.Hours()
	if window > 0 && flow.Slots.CapacitySlotHours > 0 {
		t.S = flow.Slots.CapacitySlotHours / window
		t.U = work / flow.Slots.CapacitySlotHours
		t.SizeWeightedX = sized / window
	}
	if t.Ships > 0 && t.S*t.U > 0 {
		ships := float64(t.Ships)
		t.W = work / ships
		t.X = t.S * t.U / t.W
		t.Split = WSplit{FirstPass: total.FirstPass / ships, Rework: total.Rework / ships, Waste: total.Waste / ships, Gaps: total.Gaps / ships}
	}
	return t
}

func shippedIDs(cycles []Cycle) map[int]bool {
	shipped := make(map[int]bool, len(cycles))
	for _, c := range cycles {
		shipped[c.ID] = c.Shipped
	}
	return shipped
}

func roundHours(c lanetime.Cycle) (first, rework float64) {
	seen := map[string]bool{}
	for _, s := range c.Spans {
		h := s.End.Sub(s.Start).Hours()
		if seen[s.Phase] {
			rework += h
		} else {
			first += h
		}
		seen[s.Phase] = true
	}
	return first, rework
}

func (t Throughput) Readings() []qualitypanel.Reading {
	wave := waveWindow(t.Wave)
	measured := boolInt(t.S > 0)
	perShip := boolInt(t.Ships > 0 && t.W > 0) * t.Ships
	row := func(index, suffix string, v float64, n int) qualitypanel.Reading {
		return censusBase{index: index, source: throughputSource, origin: throughputOrigin}.reading(wave+"/"+suffix, v, n)
	}
	return []qualitypanel.Reading{
		row(calendarIndex, "x-per-hour", t.X, perShip),
		row(calendarIndex, "size-weighted-x", t.SizeWeightedX, measured*t.SizeKnown),
		row(calendarIndex, "backlog-trend", t.Backlog, boolInt(t.Started > 0)),
		row(utilizationIndex, "slots", t.S, measured),
		row(utilizationIndex, "lane-hours-over-capacity", t.U, measured),
		row(costIndex, "w-lane-hours", t.W, perShip),
		row(costIndex, "w-first-pass", t.Split.FirstPass, perShip),
		row(costIndex, "w-rework", t.Split.Rework, perShip),
		row(costIndex, "w-waste", t.Split.Waste, perShip),
		row(costIndex, "w-gaps", t.Split.Gaps, perShip),
		row(costIndex, "parked-lane-hours", t.ParkedHours, t.Parked),
	}
}

func ThroughputReadings(flows []WaveFlow, cycles []Cycle, packages map[int]float64) []qualitypanel.Reading {
	var out []qualitypanel.Reading
	for _, f := range flows {
		out = append(out, ThroughputOf(f, cycles, packages).Readings()...)
	}
	return out
}
