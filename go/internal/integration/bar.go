package integration

import "fmt"

const (
	BarSample = "sample"
	BarScores = "scores"
	BarFlakes = "flakes"
	BarMode   = "mode"

	SampleNeed    = 20
	MaxFlakeShare = 0.2

	barNotEvaluated = "not evaluated"
	barNoMode       = "no pinned merge mode"
)

var barNames = []string{BarSample, BarScores, BarFlakes, BarMode}

type BarItem struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Reason string `json:"reason,omitempty"`
}

func barOf(total PoolMeasure) []BarItem {
	return []BarItem{
		sampleItem(total),
		scoresItem(total),
		flakesItem(total),
		{Name: BarMode, Reason: barNoMode},
	}
}

func sampleItem(total PoolMeasure) BarItem {
	if total.Decided >= SampleNeed {
		return BarItem{Name: BarSample, Pass: true}
	}
	return BarItem{Name: BarSample, Reason: fmt.Sprintf("sample n=%d below %d", total.Decided, SampleNeed)}
}

func scoresItem(total PoolMeasure) BarItem {
	switch {
	case total.Scored == 0:
		return BarItem{Name: BarScores, Reason: "no scored member"}
	case total.FalseEjections > 0 || total.Escapes > 0:
		return BarItem{Name: BarScores, Reason: fmt.Sprintf("false ejections %d, escapes %d", total.FalseEjections, total.Escapes)}
	}
	return BarItem{Name: BarScores, Pass: true}
}

func flakesItem(total PoolMeasure) BarItem {
	share := total.Flake()
	switch {
	case share == nil:
		return BarItem{Name: BarFlakes, Reason: "flake share unmeasured"}
	case *share > MaxFlakeShare:
		return BarItem{Name: BarFlakes, Reason: fmt.Sprintf("flake share above %.1f", MaxFlakeShare)}
	}
	return BarItem{Name: BarFlakes, Pass: true}
}

func (r Readiness) Refusals() []BarItem {
	var refused []BarItem
	for _, name := range barNames {
		item := BarItem{Name: name, Reason: barNotEvaluated}
		for _, have := range r.Bar {
			if have.Name == name {
				item = have
			}
		}
		if !item.Pass {
			refused = append(refused, item)
		}
	}
	return refused
}

func (r Readiness) Admits() bool {
	return len(r.Clean) >= RolloutNeed && r.Fault == nil && len(r.Refusals()) == 0
}
