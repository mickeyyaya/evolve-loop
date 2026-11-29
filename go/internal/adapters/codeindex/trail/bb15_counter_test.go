package trail_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/codeindex/trail"
	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
)

func TestBB15Counter_OneIndexBuildStartsNoMoreProcessesThanRecorded(t *testing.T) {
	t.Parallel()
	log := &callLog{}
	run := replying(t, log, func([]string) reply { return reply{} })
	backend := trail.New(trail.Config{Bin: testBin, IndexDir: testIndexDir, Run: run})

	if err := backend.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	log.mu.Lock()
	starts := len(log.calls)
	log.mu.Unlock()
	if starts == 0 {
		t.Fatal("Refresh started no process; the counting run was not reached")
	}
	if err := counterbudget.Check(filepath.Join("testdata", "bb15-counter.json"), starts); err != nil {
		t.Fatalf("index build process starts: %v", err)
	}
}
