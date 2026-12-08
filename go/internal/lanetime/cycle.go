package lanetime

import (
	"slices"
	"strings"
	"time"
)

type Span struct {
	Phase   string
	Start   time.Time
	End     time.Time
	Verdict string
}

type Call struct {
	Phase string
	CLI   string
	Start time.Time
	End   time.Time
}

type LockWait struct {
	At     time.Time
	Wait   time.Duration
	Caller string
}

func (w LockWait) IsGate() bool { return w.Caller == "" || w.Caller == CallerGate }

func (s Span) holds(at time.Time) bool { return !at.Before(s.Start) && !at.After(s.End) }

func (s Span) HoldsCall(c Call) bool {
	return c.Phase == s.Phase && c.End.After(c.Start) && s.holds(c.Start)
}

func (s Span) HoldsLockWait(w LockWait) bool { return w.Wait > 0 && s.holds(w.At) }

func (c Cycle) SpanOfCall(call Call) int {
	for i := len(c.Spans) - 1; i >= 0; i-- {
		if c.Spans[i].HoldsCall(call) {
			return i
		}
	}
	return -1
}

func (c Cycle) SpanOfLockWait(w LockWait) int {
	return slices.IndexFunc(c.Spans, func(s Span) bool { return s.HoldsLockWait(w) })
}

type Cycle struct {
	ID        int
	Spans     []Span
	Calls     []Call
	LockWaits []LockWait
	Unpaired  int
	Open      int
	Paused    bool
	Parks     []string
}

func (c Cycle) bounds() (time.Time, time.Time) {
	var first, last time.Time
	for _, s := range c.Spans {
		if first.IsZero() || s.Start.Before(first) {
			first = s.Start
		}
		if s.End.After(last) {
			last = s.End
		}
	}
	return first, last
}

func (c Cycle) Lane() time.Duration {
	first, last := c.bounds()
	return last.Sub(first)
}

func (c Cycle) Passed() bool {
	verdict := ""
	for _, s := range c.Spans {
		if (s.Phase == "audit" || s.Phase == "ship") && s.Verdict != "" {
			verdict = s.Verdict
		}
	}
	return verdict == "PASS"
}

func (c Cycle) BuildFamily() string {
	for _, call := range c.Calls {
		if call.Phase == "build" {
			return baseFamily(call.CLI)
		}
	}
	return ""
}

func baseFamily(cli string) string {
	s := strings.TrimSpace(cli)
	for {
		next := strings.TrimSuffix(strings.TrimSuffix(s, "-tmux"), "-p")
		if next == s {
			return s
		}
		s = next
	}
}

func SpanOf(cycles []Cycle) (time.Time, time.Time) {
	var from, to time.Time
	for _, c := range cycles {
		first, last := c.bounds()
		if from.IsZero() || first.Before(from) {
			from = first
		}
		if last.After(to) {
			to = last
		}
	}
	return from, to
}
