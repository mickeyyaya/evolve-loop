package ship

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	undoItemName  = "2026-10-08T08-00-00Z-stranded-item.json"
	undoItemBody  = `{"id":"stranded-item"}` + "\n"
	shipMarked    = `{"id":"stranded-item","consumed":{"via":"ship"}}` + "\n"
	undoGitignore = ".evolve/\n!.evolve/\n.evolve/*\n!.evolve/inbox/\n.evolve/inbox/processed/\n.evolve/inbox/processing/\n.evolve/inbox/rejected/\n"
)

type strandedLane struct{ repo, wt, src, dst string }

func newStrandedLane(t *testing.T, consumedBody string) strandedLane {
	t.Helper()
	repo, wt := makeWorktreeScenario(t)
	l := strandedLane{repo: repo, wt: wt}
	l.src, l.dst = consumptionPair(undoItemName)
	mustWrite(t, filepath.Join(wt, ".gitignore"), undoGitignore)
	mustWrite(t, filepath.Join(wt, filepath.FromSlash(l.src)), undoItemBody)
	runGit(t, wt, "add", ".gitignore", l.src)
	runGit(t, wt, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "the inbox item")
	if err := os.Remove(filepath.Join(wt, filepath.FromSlash(l.src))); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(wt, filepath.FromSlash(consumedRel)))
	mustWrite(t, filepath.Join(wt, filepath.FromSlash(l.dst)), consumedBody)
	runGit(t, wt, "add", "-A", "--", l.src, l.dst)
	return l
}

func (l strandedLane) ship(runner CmdRunner) *worktreeShip {
	opts := &Options{Class: ClassCycle, CycleID: 1, ProjectRoot: l.repo, PluginRoot: l.repo, Runner: runner, ActiveWorktree: l.wt}
	return newWorktreeShip(context.Background(), opts, &RunResult{}, "main", l.wt)
}

func (l strandedLane) staged(t *testing.T) string {
	t.Helper()
	return runGitOut(t, l.wt, "diff", "--cached", "--name-status", "--no-renames", "--", inboxRel)
}

func (l strandedLane) wantUntouched(t *testing.T) {
	t.Helper()
	if got := l.staged(t); !strings.Contains(got, "D\t"+l.src) || !strings.Contains(got, "A\t"+l.dst) {
		t.Errorf("the staged move must stay, got %q", got)
	}
}

func TestUndoUnprovenConsumption_RestoresTheItemWhenNoIntentProvesTheMove(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	s := l.ship(sysexec.DefaultRunner)

	if err := s.undoUnprovenConsumption(); err != nil {
		t.Fatalf("undo: %v", err)
	}

	if got := l.staged(t); got != "" {
		t.Errorf("no inbox path may stay staged, got %q", got)
	}
	raw, err := os.ReadFile(filepath.Join(l.wt, filepath.FromSlash(l.src)))
	if err != nil || string(raw) != undoItemBody {
		t.Errorf("the inbox item must be back in place: %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(l.wt, filepath.FromSlash(l.dst))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the consumed record must be gone, stat err %v", err)
	}
	if !containsLog(*s.result, "undid 1 inbox consumption") {
		t.Errorf("the undo must be loud: %v", s.result.Logs)
	}
}

func TestUndoUnprovenConsumption_KeepsTheMoveAnIntentProves(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	s := l.ship(sysexec.DefaultRunner)
	if err := landing.WriteIntent(intentPath(s.opts, 1), landing.Intent{Cycle: 1, Status: landing.IntentPrepared}); err != nil {
		t.Fatal(err)
	}

	if err := s.undoUnprovenConsumption(); err != nil {
		t.Fatalf("undo: %v", err)
	}

	l.wantUntouched(t)
}

func TestUndoUnprovenConsumption_LeavesStagedPathsThatAreNotAShipConsumption(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"not json":          "not json",
		"no consumed field": undoItemBody,
		"another via":       `{"consumed":{"via":"operator"}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newStrandedLane(t, body)

			if err := l.ship(sysexec.DefaultRunner).undoUnprovenConsumption(); err != nil {
				t.Fatalf("undo: %v", err)
			}

			l.wantUntouched(t)
		})
	}
}

func TestUndoUnprovenConsumption_LeavesAMoveWhoseRecordIsUnreadable(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	if err := os.Remove(filepath.Join(l.wt, filepath.FromSlash(l.dst))); err != nil {
		t.Fatal(err)
	}

	if err := l.ship(sysexec.DefaultRunner).undoUnprovenConsumption(); err != nil {
		t.Fatalf("undo: %v", err)
	}

	l.wantUntouched(t)
}

func TestUndoUnprovenConsumption_LeavesAnAddWithNoMatchingRemovalAndOtherStatuses(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	runGit(t, l.wt, "reset", "-q", "--", l.src)
	mustWrite(t, filepath.Join(l.wt, filepath.FromSlash(l.src)), `{"id":"stranded-item","edited":true}`+"\n")
	runGit(t, l.wt, "add", l.src)

	if err := l.ship(sysexec.DefaultRunner).undoUnprovenConsumption(); err != nil {
		t.Fatalf("undo: %v", err)
	}

	got := l.staged(t)
	if !strings.Contains(got, "A\t"+l.dst) || !strings.Contains(got, "M\t"+l.src) {
		t.Errorf("an edit plus an add is no consumption and must stay, got %q", got)
	}
}

func TestUndoUnprovenConsumption_LeavesAnAddInANestedConsumedDirectory(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	runGit(t, l.wt, "rm", "--cached", "-q", "--", l.dst)
	nested := consumedRel + "/c1/" + undoItemName
	mustMkdir(t, filepath.Join(l.wt, filepath.FromSlash(consumedRel+"/c1")))
	mustWrite(t, filepath.Join(l.wt, filepath.FromSlash(nested)), shipMarked)
	runGit(t, l.wt, "add", "--", nested)

	if err := l.ship(sysexec.DefaultRunner).undoUnprovenConsumption(); err != nil {
		t.Fatalf("undo: %v", err)
	}

	got := l.staged(t)
	if !strings.Contains(got, "D\t"+l.src) || !strings.Contains(got, "A\t"+nested) {
		t.Errorf("an add outside the flat consumed path is no consumption pair and must stay, got %q", got)
	}
}

func TestUndoUnprovenConsumption_FailsLoudlyWhenAGitStepFails(t *testing.T) {
	t.Parallel()
	for _, verb := range []string{"diff", "reset", "checkout"} {
		t.Run(verb, func(t *testing.T) {
			t.Parallel()
			l := newStrandedLane(t, shipMarked)
			fault := &gitFault{when: argvStarts(verb), exit: 2, next: sysexec.DefaultRunner}

			err := l.ship(fault.runner()).undoUnprovenConsumption()

			wantShipErr(t, err, core.CodeGitStageFailed, core.ShipClassTransient, "cannot undo the inbox consumption")
		})
	}
}

func TestUndoUnprovenConsumption_FailsLoudlyWhenTheRecordCannotBeRemoved(t *testing.T) {
	t.Parallel()
	skipWhenRoot(t)
	l := newStrandedLane(t, shipMarked)
	readOnlyDir(t, filepath.Join(l.wt, filepath.FromSlash(consumedRel)))

	err := l.ship(sysexec.DefaultRunner).undoUnprovenConsumption()

	wantShipErr(t, err, core.CodeGitStageFailed, core.ShipClassTransient, "cannot undo the inbox consumption")
}

func TestUndoUnprovenConsumption_FailsLoudlyWhenTheLockOrTheIntentIsUnavailable(t *testing.T) {
	t.Parallel()
	t.Run("lock", func(t *testing.T) {
		t.Parallel()
		l := newStrandedLane(t, shipMarked)
		s := l.ship(sysexec.DefaultRunner)
		s.opts.shipLock = func(string) (func(), error) { return nil, errors.New("lock held") }

		wantShipErr(t, s.undoUnprovenConsumption(), core.CodeGitIO, core.ShipClassTransient, "lock held")
	})
	t.Run("intent", func(t *testing.T) {
		t.Parallel()
		l := newStrandedLane(t, shipMarked)
		s := l.ship(sysexec.DefaultRunner)
		s.opts.CycleID = 0
		mustWrite(t, s.opts.cycleStateFile(), "{not json")

		wantShipErr(t, s.undoUnprovenConsumption(), core.CodeStateIO, core.ShipClassTransient, "the cycle identity is unreadable")
	})
}

func TestUndoStrandedConsumption_ActsOnlyOnACycleShipFromItsWorktree(t *testing.T) {
	t.Parallel()
	cases := map[string]func(o *Options){
		"manual class": func(o *Options) { o.Class = ClassManual },
		"dry run":      func(o *Options) { o.DryRun = true },
		"push only":    func(o *Options) { o.PushOnly = true },
		"no worktree":  func(o *Options) { o.ActiveWorktree = "" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newStrandedLane(t, shipMarked)
			opts := l.ship(sysexec.DefaultRunner).opts
			change(opts)

			if err := undoStrandedConsumption(context.Background(), opts, &RunResult{}); err != nil {
				t.Fatalf("undo: %v", err)
			}

			l.wantUntouched(t)
		})
	}
}

func TestUndoStrandedConsumption_RunsNoGitWhenTheLaneHoldsNoConsumedRecord(t *testing.T) {
	t.Parallel()
	repo, wt := makeWorktreeScenario(t)
	fault := &gitFault{when: func([]string) bool { return false }, next: sysexec.DefaultRunner}
	opts := &Options{Class: ClassCycle, CycleID: 1, ProjectRoot: repo, Runner: fault.runner(), ActiveWorktree: wt}

	if err := undoStrandedConsumption(context.Background(), opts, &RunResult{}); err != nil {
		t.Fatalf("undo: %v", err)
	}

	if len(fault.calls) != 0 {
		t.Errorf("a lane with no consumed record needs no git call, got %v", fault.calls)
	}
}

func TestUndoStrandedConsumption_UndoesInTheActiveWorktree(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)

	if err := undoStrandedConsumption(context.Background(), l.ship(sysexec.DefaultRunner).opts, &RunResult{}); err != nil {
		t.Fatalf("undo: %v", err)
	}

	if got := l.staged(t); got != "" {
		t.Errorf("no inbox path may stay staged, got %q", got)
	}
}

func TestUndoStrandedConsumption_LeavesAnUnresolvableWorktreeToTheLandingStage(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	opts := l.ship(sysexec.DefaultRunner).opts
	opts.WorkspacePath = t.TempDir()
	mustWrite(t, filepath.Join(opts.WorkspacePath, core.RunStateFile), `{"active_worktree":"/elsewhere"}`)

	if err := undoStrandedConsumption(context.Background(), opts, &RunResult{}); err != nil {
		t.Fatalf("the landing stage reports an unresolvable worktree, not the undo: %v", err)
	}

	l.wantUntouched(t)
}

func TestRun_AFailedConsumptionUndoStopsTheShipBeforeAnyGate(t *testing.T) {
	t.Parallel()
	l := newStrandedLane(t, shipMarked)
	fault := &gitFault{when: argvStarts("diff", "--cached", "--name-status"), exit: 2, next: sysexec.DefaultRunner}
	opts := *l.ship(fault.runner()).opts
	opts.CommitMessage = "evolve-cycle 1"

	res, err := runShip(t, l.repo, opts)

	wantShipErr(t, err, core.CodeGitStageFailed, core.ShipClassTransient, "cannot undo the inbox consumption")
	if res.ExitCode == ExitOK {
		t.Errorf("exit = %d, want a failure", res.ExitCode)
	}
}
