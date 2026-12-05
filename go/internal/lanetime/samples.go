package lanetime

import (
	"sort"
	"time"
)

type PhaseSample struct {
	Phase        string          `json:"phase"`
	Start        time.Time       `json:"start"`
	End          time.Time       `json:"end"`
	Verdict      string          `json:"verdict,omitempty"`
	Time         time.Duration   `json:"time"`
	Model        time.Duration   `json:"model"`
	Host         time.Duration   `json:"host"`
	LockWait     time.Duration   `json:"lock_wait"`
	LockWaitGate time.Duration   `json:"lock_wait_gate"`
	Gates        []time.Duration `json:"gates"`
}

type CycleSample struct {
	Cycle  int           `json:"cycle"`
	Lane   time.Duration `json:"lane"`
	Phases []PhaseSample `json:"phases"`
}

func SamplesOf(cycles []Cycle) []CycleSample {
	out := make([]CycleSample, 0, len(cycles))
	for _, c := range cycles {
		calls, waits := c.recordsBySpan()
		sample := CycleSample{Cycle: c.ID, Lane: c.Lane(), Phases: make([]PhaseSample, 0, len(c.Spans))}
		for i, s := range c.Spans {
			sample.Phases = append(sample.Phases, sampleOf(s, calls[i], waits[i]))
		}
		out = append(out, sample)
	}
	return out
}

type spanWaits struct{ gate, all time.Duration }

func (c Cycle) recordsBySpan() ([][]Call, []spanWaits) {
	calls := make([][]Call, len(c.Spans))
	waits := make([]spanWaits, len(c.Spans))
	for _, call := range c.Calls {
		if i := c.SpanOfCall(call); i >= 0 {
			calls[i] = append(calls[i], call)
		}
	}
	for _, w := range c.LockWaits {
		if i := c.SpanOfLockWait(w); i >= 0 {
			waits[i].all += w.Wait
			if w.IsGate() {
				waits[i].gate += w.Wait
			}
		}
	}
	for _, in := range calls {
		sort.Slice(in, func(a, b int) bool { return in[a].Start.Before(in[b].Start) })
	}
	return calls, waits
}

func sampleOf(s Span, in []Call, wait spanWaits) PhaseSample {
	total := s.End.Sub(s.Start)
	var model time.Duration
	for _, call := range in {
		model += overlap(call, s)
	}
	model = min(model, total)
	host := total - model
	return PhaseSample{
		Phase: s.Phase, Start: s.Start, End: s.End, Verdict: s.Verdict,
		Time: total, Model: model, Host: host,
		LockWait: min(wait.all, host), LockWaitGate: min(wait.gate, host),
		Gates: append([]time.Duration{}, gatesAfter(s, in)...),
	}
}
