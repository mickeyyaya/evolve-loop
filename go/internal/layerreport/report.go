package layerreport

import (
	"cmp"
	"slices"

	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

func Build(in, ref Collected, noiseFloor float64) Report {
	rep := Report{Cycles: in.Cycles, RefCycles: ref.Cycles, Lane: rowOf(Segment{layerLane, laneName}, in, ref, noiseFloor), Residual: residualRows(in.Residual)}
	segs := make([]Segment, 0, len(in.Segments))
	for seg := range in.Segments {
		segs = append(segs, seg)
	}
	slices.SortFunc(segs, func(a, b Segment) int {
		return cmp.Or(
			cmp.Compare(layerRank(a.Layer), layerRank(b.Layer)),
			cmp.Compare(sum(in.Segments[b]), sum(in.Segments[a])),
			cmp.Compare(a.Name, b.Name),
		)
	})
	for _, seg := range segs {
		rep.Rows = append(rep.Rows, rowOf(seg, in, ref, noiseFloor))
	}
	return rep
}

func layerRank(layer string) int {
	if layer == layerPhase {
		return 0
	}
	return 1
}

func sum(x []float64) float64 {
	var total float64
	for _, v := range x {
		total += v
	}
	return total
}

func rowOf(seg Segment, in, ref Collected, noiseFloor float64) Row {
	s, r := in.Series(seg.Layer, seg.Name), ref.Series(seg.Layer, seg.Name)
	row := Row{Layer: seg.Layer, Segment: seg.Name, N: len(s), Rate: ratio(float64(len(s)), float64(in.Cycles)), RefN: len(r), P50: p50Of(s), RefP50: p50Of(r), Verdict: latverdict.NoReference}
	if len(r) > 0 {
		j := latverdict.Judge(r, s, noiseFloor)
		row.Verdict, row.P, row.DeltaPct = j.Verdict, min(j.PMW, j.PKS), j.DeltaPct()
	}
	return row
}

func p50Of(x []float64) *float64 {
	if len(x) < latverdict.MinSamples {
		return nil
	}
	m := latverdict.Median(x)
	return &m
}

func ratio(n, d float64) float64 {
	if d == 0 {
		return 0
	}
	return n / d
}

func residualRows(by map[string]Residual) []ResidualRow {
	rows := make([]ResidualRow, 0, len(by))
	for phase, r := range by {
		rows = append(rows, ResidualRow{Phase: phase, Share: ratio(float64(r.Self), float64(r.Wall))})
	}
	slices.SortFunc(rows, func(a, b ResidualRow) int { return cmp.Compare(a.Phase, b.Phase) })
	return rows
}
