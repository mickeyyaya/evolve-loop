package signalcenter

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
)

const bb9RecordPath = "testdata/bb9-counter.json"

func discardListener(Event) {}

func emitAllocs() int {
	c := New(WithClock(fixedClock()), WithPID(1))
	c.Subscribe(discardListener)
	e := infoEvent("counter")
	return int(testing.AllocsPerRun(200, func() {
		c.Emit(e)
		c.Flush()
	}))
}

func TestBB9_EmitAllocationsStayWithinTheRecord(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector adds allocations; the record holds the plain count")
	}
	if err := counterbudget.Check(bb9RecordPath, emitAllocs()); err != nil {
		t.Fatalf("allocations for each emit: %v", err)
	}
}
