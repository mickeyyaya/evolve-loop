package ledger

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
)

const bb8CounterRecord = "testdata/bb8-counter.json"

func measureAppendAllocs(t *testing.T) int {
	t.Helper()
	l := New(filepath.Join(t.TempDir(), ".evolve"))
	ctx := context.Background()
	if err := l.Append(ctx, benchEntry(0)); err != nil {
		t.Fatal(err)
	}
	entry := benchEntry(1)
	return int(testing.AllocsPerRun(50, func() {
		if err := l.Append(ctx, entry); err != nil {
			t.Fatal(err)
		}
	}))
}

func TestBB8Counter_AppendAllocationsStayWithinRecord(t *testing.T) {
	if raceEnabled {
		t.Skip("race instrumentation adds allocations")
	}
	got := measureAppendAllocs(t)
	t.Logf("allocations for each append: %d", got)
	if err := counterbudget.Check(bb8CounterRecord, got); err != nil {
		t.Fatalf("append allocations %d: %v", got, err)
	}
}
