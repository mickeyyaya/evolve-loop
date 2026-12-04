package lanetime

import (
	"testing"
	"time"
)

var holdsBase = time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)

func holdsSpan(phase string, from, to int) Span {
	return Span{Phase: phase, Start: holdsBase.Add(time.Duration(from) * time.Minute), End: holdsBase.Add(time.Duration(to) * time.Minute)}
}

func holdsAt(minute int) time.Time { return holdsBase.Add(time.Duration(minute) * time.Minute) }

func TestSpanHoldsCall_TheStartDecidesAndTheCallHasALength(t *testing.T) {
	t.Parallel()
	s := holdsSpan("build", 10, 20)
	cases := []struct {
		name string
		call Call
		want bool
	}{
		{"starts inside", Call{Phase: "build", Start: holdsAt(12), End: holdsAt(14)}, true},
		{"starts on the span start", Call{Phase: "build", Start: holdsAt(10), End: holdsAt(11)}, true},
		{"starts on the span end", Call{Phase: "build", Start: holdsAt(20), End: holdsAt(21)}, true},
		{"ends after the span", Call{Phase: "build", Start: holdsAt(19), End: holdsAt(25)}, true},
		{"starts before the span", Call{Phase: "build", Start: holdsAt(9), End: holdsAt(12)}, false},
		{"starts after the span", Call{Phase: "build", Start: holdsAt(21), End: holdsAt(22)}, false},
		{"another phase", Call{Phase: "audit", Start: holdsAt(12), End: holdsAt(14)}, false},
		{"zero length", Call{Phase: "build", Start: holdsAt(12), End: holdsAt(12)}, false},
		{"ends before it starts", Call{Phase: "build", Start: holdsAt(14), End: holdsAt(12)}, false},
	}
	for _, c := range cases {
		if got := s.HoldsCall(c.call); got != c.want {
			t.Errorf("%s: HoldsCall = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSpanHoldsLockWait_TheStampDecidesAndTheWaitIsAboveZero(t *testing.T) {
	t.Parallel()
	s := holdsSpan("build", 10, 20)
	cases := []struct {
		name string
		wait LockWait
		want bool
	}{
		{"stamped inside", LockWait{At: holdsAt(15), Wait: time.Minute}, true},
		{"stamped on the span start", LockWait{At: holdsAt(10), Wait: time.Minute}, true},
		{"stamped on the span end", LockWait{At: holdsAt(20), Wait: time.Minute}, true},
		{"waited from before the span", LockWait{At: holdsAt(11), Wait: 5 * time.Minute}, true},
		{"stamped before", LockWait{At: holdsAt(9), Wait: time.Minute}, false},
		{"stamped after", LockWait{At: holdsAt(21), Wait: time.Minute}, false},
		{"no wait", LockWait{At: holdsAt(15), Wait: 0}, false},
		{"negative wait", LockWait{At: holdsAt(15), Wait: -time.Second}, false},
	}
	for _, c := range cases {
		if got := s.HoldsLockWait(c.wait); got != c.want {
			t.Errorf("%s: HoldsLockWait = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCycleSpanOfCall_TheLastSpanOfTheCallsPhaseThatHoldsItBecauseTheStartIsStamped(t *testing.T) {
	t.Parallel()
	c := Cycle{Spans: []Span{holdsSpan("scout", 0, 10), holdsSpan("build", 10, 20), holdsSpan("build", 20, 30)}}
	if got := c.SpanOfCall(Call{Phase: "build", Start: holdsAt(20), End: holdsAt(22)}); got != 2 {
		t.Errorf("a call on the shared boundary: span %d, want the later span 2", got)
	}
	if got := c.SpanOfCall(Call{Phase: "build", Start: holdsAt(12), End: holdsAt(14)}); got != 1 {
		t.Errorf("a call inside the first build span: span %d, want 1", got)
	}
	if got := c.SpanOfCall(Call{Phase: "build", Start: holdsAt(25), End: holdsAt(27)}); got != 2 {
		t.Errorf("a call in the second build span: span %d, want 2", got)
	}
	if got := c.SpanOfCall(Call{Phase: "audit", Start: holdsAt(25), End: holdsAt(27)}); got != -1 {
		t.Errorf("a call of a phase with no span: span %d, want -1", got)
	}
}

func TestCycleSpanOfLockWait_TheFirstSpanThatHoldsTheStampBecauseTheEndIsStamped(t *testing.T) {
	t.Parallel()
	c := Cycle{Spans: []Span{holdsSpan("scout", 0, 10), holdsSpan("build", 10, 20)}}
	if got := c.SpanOfLockWait(LockWait{At: holdsAt(10), Wait: time.Minute}); got != 0 {
		t.Errorf("a stamp on the shared boundary: span %d, want the earlier span 0", got)
	}
	if got := c.SpanOfLockWait(LockWait{At: holdsAt(15), Wait: time.Minute}); got != 1 {
		t.Errorf("a stamp inside build: span %d, want 1", got)
	}
	if got := c.SpanOfLockWait(LockWait{At: holdsAt(15)}); got != -1 {
		t.Errorf("a wait of zero: span %d, want -1", got)
	}
	if got := c.SpanOfLockWait(LockWait{At: holdsAt(40), Wait: time.Minute}); got != -1 {
		t.Errorf("a stamp outside every span: span %d, want -1", got)
	}
}
