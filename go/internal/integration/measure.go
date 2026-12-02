package integration

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration/landqueue"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

type PoolMeasure struct {
	Decided        int
	Ejected        int
	Promoted       int
	Verifies       int
	Trees          int
	FlakyTrees     int
	Scored         int
	FalseEjections int
	Escapes        int
	Unscored       int
	T              []time.Duration
	Wait           []time.Duration
}

func (m PoolMeasure) PInt() *float64 { return lanetime.Share(m.Ejected, m.Decided) }

func (m PoolMeasure) Flake() *float64 { return lanetime.Share(m.FlakyTrees, m.Trees) }

func (m PoolMeasure) RunsPerLanded() *float64 { return lanetime.Share(m.Verifies, m.Promoted) }

func PoolMeasureOf(rec WaveRecord, version string) PoolMeasure {
	var m PoolMeasure
	if rec.Queue == nil {
		return m
	}
	counted := map[string]landqueue.Verify{}
	for _, v := range rec.Queue.Verifies {
		if v.DeciderVersion == version {
			counted[v.ID] = v
		}
	}
	decided := map[int]bool{}
	for _, v := range counted {
		if v.Promoted {
			for _, member := range v.Members {
				decided[member] = true
			}
		}
	}
	m.Promoted = len(decided)
	for _, e := range rec.Queue.Ejections {
		if _, ok := counted[e.Verify]; ok && !decided[e.Member] {
			decided[e.Member] = true
			m.Ejected++
		}
	}
	m.Decided = len(decided)
	m.scoreMembers(rec, decided)
	m.timeVerifies(rec.Queue.Verifies, counted)
	return m
}

func (m *PoolMeasure) scoreMembers(rec WaveRecord, decided map[int]bool) {
	for member := range decided {
		switch rec.Members[member].Score {
		case landqueue.ScoreCorrect:
			m.Scored++
		case landqueue.ScoreFalseEjection:
			m.Scored++
			m.FalseEjections++
		case landqueue.ScoreEscape:
			m.Scored++
			m.Escapes++
		case landqueue.ScoreUnscored:
			m.Unscored++
		}
	}
}

func (m *PoolMeasure) timeVerifies(ordered []landqueue.Verify, counted map[string]landqueue.Verify) {
	firstRed := map[string]time.Time{}
	greens := map[string][]time.Time{}
	for _, v := range ordered {
		if _, ok := counted[v.ID]; !ok || (v.Outcome != landqueue.OutcomeGreen && v.Outcome != landqueue.OutcomeRed) {
			continue
		}
		m.Verifies++
		m.T = append(m.T, v.EndedAt.Sub(v.StartedAt))
		m.Wait = append(m.Wait, v.StartedAt.Sub(v.OpenedAt))
		if v.Tree == "" {
			continue
		}
		if _, seen := firstRed[v.Tree]; !seen {
			firstRed[v.Tree] = time.Time{}
			greens[v.Tree] = nil
		}
		if v.Outcome == landqueue.OutcomeGreen {
			greens[v.Tree] = append(greens[v.Tree], v.EndedAt)
		} else if at := firstRed[v.Tree]; at.IsZero() || v.EndedAt.Before(at) {
			firstRed[v.Tree] = v.EndedAt
		}
	}
	m.Trees = len(firstRed)
	for tree, red := range firstRed {
		if !red.IsZero() && slices.ContainsFunc(greens[tree], func(g time.Time) bool { return g.After(red) }) {
			m.FlakyTrees++
		}
	}
}

func SumMeasures(ms []PoolMeasure) PoolMeasure {
	var sum PoolMeasure
	for _, m := range ms {
		sum.Decided += m.Decided
		sum.Ejected += m.Ejected
		sum.Promoted += m.Promoted
		sum.Verifies += m.Verifies
		sum.Trees += m.Trees
		sum.FlakyTrees += m.FlakyTrees
		sum.Scored += m.Scored
		sum.FalseEjections += m.FalseEjections
		sum.Escapes += m.Escapes
		sum.Unscored += m.Unscored
		sum.T = append(sum.T, m.T...)
		sum.Wait = append(sum.Wait, m.Wait...)
	}
	return sum
}

func Percentile(durations []time.Duration, p int) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(durations))
	rank := int(math.Ceil(float64(p) / 100 * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

func shareText(share *float64) string {
	if share == nil {
		return "none"
	}
	return fmt.Sprintf("%.2f", *share)
}

func MeasureLine(m PoolMeasure) string {
	line := fmt.Sprintf("measure: n=%d, p_int %s, flake share %s, ", m.Decided, shareText(m.PInt()), shareText(m.Flake()))
	if len(m.T) == 0 {
		return line + "no run"
	}
	line += fmt.Sprintf("T p50 %s p90 %s, wait p50 %s p90 %s", Percentile(m.T, 50), Percentile(m.T, 90), Percentile(m.Wait, 50), Percentile(m.Wait, 90))
	return line + ", runs per landed " + shareText(m.RunsPerLanded())
}
