package wavemeasure

import (
	"sort"
	"time"
)

const (
	FieldWidthSized = "width_sized"
	CodeAdmitWait   = "LOOP_ORCH_ADMIT_WAIT"
)

type Lane struct {
	Start    time.Time
	End      time.Time
	Landed   bool
	Conflict bool
}

type Supply struct {
	Admissible         int `json:"admissible"`
	WaitingCell        int `json:"waiting_cell"`
	WaitingDeps        int `json:"waiting_deps"`
	ConsoleRouteFact   int `json:"console_route_fact"`
	ConsoleRouteNoFact int `json:"console_route_no_fact"`
	ConsoleKind        int `json:"console_kind"`
	ConsoleProtected   int `json:"console_protected"`
}

type Facts struct {
	Start          time.Time
	End            time.Time
	WidthSized     int
	Lanes          []Lane
	AdmissionWaits int
	Supply         *Supply

	OptimisticAdmissions int
	OptimisticFailures   int
	FileGrainAdmissions  int
	FileGrainFailures    int

	Cycles []CycleSpend
}

type Measures struct {
	WidthSized     int     `json:"width_sized"`
	WidthRealized  int     `json:"width_realized"`
	Utilization    float64 `json:"utilization"`
	ConflictRate   float64 `json:"conflict_rate"`
	Conflicts      int     `json:"conflicts"`
	Landed         int     `json:"landed"`
	AdmissionWaits int     `json:"admission_waits"`

	OptimisticAdmissions  int     `json:"optimistic_admissions"`
	OptimisticFailures    int     `json:"optimistic_failures"`
	OptimisticFailureRate float64 `json:"optimistic_failure_rate"`

	FileGrainAdmissions  int     `json:"file_grain_admissions"`
	FileGrainFailures    int     `json:"file_grain_failures"`
	FileGrainFailureRate float64 `json:"file_grain_failure_rate"`

	Supply *Supply `json:"supply,omitempty"`

	Cost Cost `json:"cost"`
}

func Compute(f Facts, now time.Time) Measures {
	m := Measures{
		WidthSized:            f.WidthSized,
		AdmissionWaits:        f.AdmissionWaits,
		OptimisticAdmissions:  f.OptimisticAdmissions,
		OptimisticFailures:    f.OptimisticFailures,
		OptimisticFailureRate: failureRate(f.OptimisticFailures, f.OptimisticAdmissions),
		FileGrainAdmissions:   f.FileGrainAdmissions,
		FileGrainFailures:     f.FileGrainFailures,
		FileGrainFailureRate:  failureRate(f.FileGrainFailures, f.FileGrainAdmissions),
		Cost:                  computeCost(f.Cycles),
	}
	if f.Supply != nil {
		supply := *f.Supply
		m.Supply = &supply
	}
	for _, l := range f.Lanes {
		if l.Landed {
			m.Landed++
			if l.Conflict {
				m.Conflicts++
			}
		}
	}
	if m.Landed > 0 {
		m.ConflictRate = float64(m.Conflicts) / float64(m.Landed)
	}
	start, end := f.Start, orNow(f.End, now)
	if !end.After(start) {
		return m
	}
	spans := clip(f.Lanes, start, end, now)
	runTime := end.Sub(start)
	if f.WidthSized > 0 {
		m.Utilization = float64(busy(spans)) / (float64(f.WidthSized) * float64(runTime))
	}
	m.WidthRealized = weightedMedian(widthTime(spans, start, end), runTime)
	return m
}

type span struct{ from, to time.Time }

func failureRate(failures, admissions int) float64 {
	if admissions <= 0 {
		return 0
	}
	return float64(failures) / float64(admissions)
}

func orNow(t, now time.Time) time.Time {
	if t.IsZero() {
		return now
	}
	return t
}

func clip(lanes []Lane, start, end, now time.Time) []span {
	var out []span
	for _, l := range lanes {
		if l.Start.IsZero() {
			continue
		}
		from, to := maxTime(l.Start, start), minTime(orNow(l.End, now), end)
		if to.After(from) {
			out = append(out, span{from: from, to: to})
		}
	}
	return out
}

func busy(spans []span) time.Duration {
	var total time.Duration
	for _, s := range spans {
		total += s.to.Sub(s.from)
	}
	return total
}

type edge struct {
	at    time.Time
	delta int
}

func widthTime(spans []span, start, end time.Time) map[int]time.Duration {
	edges := []edge{{at: end}}
	for _, s := range spans {
		edges = append(edges, edge{at: s.from, delta: 1}, edge{at: s.to, delta: -1})
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].at.Before(edges[j].at) })
	out := map[int]time.Duration{}
	width, last := 0, start
	for _, e := range edges {
		out[width] += e.at.Sub(last)
		width, last = width+e.delta, e.at
	}
	return out
}

func weightedMedian(byWidth map[int]time.Duration, total time.Duration) int {
	widths := make([]int, 0, len(byWidth))
	for w := range byWidth {
		widths = append(widths, w)
	}
	sort.Ints(widths)
	var seen time.Duration
	for _, w := range widths {
		seen += byWidth[w]
		if 2*seen >= total {
			return w
		}
	}
	return 0
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
