package lanetime

import "time"

type PhaseSample struct {
	Phase    string          `json:"phase"`
	Start    time.Time       `json:"start"`
	End      time.Time       `json:"end"`
	Verdict  string          `json:"verdict,omitempty"`
	Time     time.Duration   `json:"time"`
	Model    time.Duration   `json:"model"`
	Host     time.Duration   `json:"host"`
	LockWait time.Duration   `json:"lock_wait"`
	Gates    []time.Duration `json:"gates"`
}

type CycleSample struct {
	Cycle  int           `json:"cycle"`
	Lane   time.Duration `json:"lane"`
	Phases []PhaseSample `json:"phases"`
}

func SamplesOf(cycles []Cycle) []CycleSample {
	out := make([]CycleSample, 0, len(cycles))
	for _, c := range cycles {
		used := make([]bool, len(c.LockWaits))
		sample := CycleSample{Cycle: c.ID, Lane: c.Lane(), Phases: make([]PhaseSample, 0, len(c.Spans))}
		for _, s := range c.Spans {
			sample.Phases = append(sample.Phases, sampleOf(s, c, used))
		}
		out = append(out, sample)
	}
	return out
}

func sampleOf(s Span, c Cycle, used []bool) PhaseSample {
	in := callsIn(s, c.Calls)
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
		LockWait: min(claimLockWait(s, c.LockWaits, used), host),
		Gates:    append([]time.Duration{}, gatesAfter(s, in)...),
	}
}

func claimLockWait(s Span, waits []LockWait, used []bool) time.Duration {
	var total time.Duration
	for i, w := range waits {
		if !used[i] && w.Wait > 0 && !w.At.Before(s.Start) && !w.At.After(s.End) {
			total += w.Wait
			used[i] = true
		}
	}
	return total
}
