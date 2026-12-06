package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestLaneFinalDiff_ResolvesCycleWorktreeDiffAndStartOversightWiresPhases(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	repo.Write("tracked.txt", "before\n")
	repo.Git("add", "tracked.txt")
	repo.Git("commit", "-m", "init")
	base := repo.Git("rev-parse", "HEAD")

	wt := filepath.Join(t.TempDir(), "wt")
	repo.Git("worktree", "add", "--detach", wt, base)
	if err := os.WriteFile(filepath.Join(wt, "tracked.txt"), []byte("after\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	b, _ := iscsCoordinator(repo.Dir, paths.EvolveDirOf(repo.Dir), nil)
	b.ctx = context.Background()
	b.oversightSource = func() (orchestrator.Source, error) { return newScriptedOversightSource(), nil }

	cycle := 42
	ws := paths.RunWorkspace(repo.Dir, cycle)
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(core.CycleState{CycleID: cycle, ActiveWorktree: wt, WorktreeBaseSHA: base})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, core.CycleStateFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	emptyCycle := 43
	emptyWS := paths.RunWorkspace(repo.Dir, emptyCycle)
	if err := os.MkdirAll(emptyWS, 0o755); err != nil {
		t.Fatal(err)
	}
	emptyRaw, err := json.Marshal(core.CycleState{CycleID: emptyCycle})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyWS, core.RunStateFile), emptyRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	locate := func(l orchestrator.Lane) (int, bool) {
		switch l.Key {
		case "lane-a":
			return cycle, true
		case "lane-empty":
			return emptyCycle, true
		case "lane-no-state":
			return 44, true
		default:
			return 0, false
		}
	}
	fn := b.laneFinalDiff(locate)
	if got := fn(orchestrator.Lane{Key: "lane-a"}); !slices.Equal(got, []string{"tracked.txt"}) {
		t.Fatalf("laneFinalDiff(lane-a) = %v, want [tracked.txt]", got)
	}
	if got := fn(orchestrator.Lane{Key: "lane-empty"}); got != nil {
		t.Fatalf("laneFinalDiff(lane-empty) = %v, want nil", got)
	}
	if got := fn(orchestrator.Lane{Key: "lane-no-state"}); got != nil {
		t.Fatalf("laneFinalDiff(lane-no-state) = %v, want nil", got)
	}
	if got := fn(orchestrator.Lane{Key: "missing"}); got != nil {
		t.Fatalf("laneFinalDiff(missing) = %v, want nil", got)
	}
	if got := b.laneFinalDiff(nil)(orchestrator.Lane{Key: "lane-a"}); got != nil {
		t.Fatalf("laneFinalDiff(nil locator) = %v, want nil", got)
	}

	pool := orchestrator.Pool{Phases: orchestrator.NewLanePhases(), Locate: locate}
	stop := b.startOversight(context.Background(), enforceOrchestratorFleet(), pool, orchestrator.NewIntake(2))
	stop()
}

func enforceOrchestratorFleet() policy.FleetConfig {
	return policy.FleetConfig{Count: 2, Concurrency: 2, Orchestrator: enforceOrchestrator}
}
