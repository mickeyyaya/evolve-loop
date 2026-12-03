package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclefacts"
)

var errNoLeaf = errors.New("no salvage leaf")

type fakeLeaf struct {
	dir        string
	runErr     error
	treeErr    error
	runCycle   int
	treeCycle  int
	treeTarget string
}

func (f *fakeLeaf) RestoreRunFiles(cycle int, workspace string) ([]string, error) {
	f.runCycle = cycle
	if f.runErr != nil {
		return nil, f.runErr
	}
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		body, err := os.ReadFile(filepath.Join(f.dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(workspace, e.Name()), body, 0o644); err != nil {
			return nil, err
		}
		names = append(names, e.Name())
	}
	return names, nil
}

func (f *fakeLeaf) RestoreTree(cycle int, worktree string) error {
	f.treeCycle, f.treeTarget = cycle, worktree
	return f.treeErr
}

func releaseRunDirToLeaf(t *testing.T) func(m continuation.Continuation) []Option {
	t.Helper()
	return func(m continuation.Continuation) []Option {
		runDir := filepath.Dir(m.FindingsPath)
		leaf := &fakeLeaf{dir: filepath.Join(t.TempDir(), "leaf")}
		if err := os.Rename(runDir, leaf.dir); err != nil {
			t.Fatal(err)
		}
		return []Option{WithLeafRestorer(leaf)}
	}
}

func TestRunCycle_AnAdoptionAfterTheReleaseGetsTheFindingsOfTheFailedAudit(t *testing.T) {
	t.Parallel()
	verdict := `{"results":[{"ac_id":"regression/TestKeepsTheCacheKey","result":"red","is_regression":true}]}`
	req := adoptWithRelease(t, 91, verdict, priorAttemptFindings, releaseRunDirToLeaf(t))

	if !strings.Contains(req.Context["continuation_findings"], "EGPS red_count=1") {
		t.Errorf("the findings must come back from the leaf, not none; got %q", req.Context["continuation_findings"])
	}
	if got := req.Context[CtxKeyContinuationRepairFirst]; !strings.HasPrefix(got, "FIRST ACTION:") || !strings.Contains(got, "TestKeepsTheCacheKey") {
		t.Errorf("the repair-first directive must come back from the leaf; got %q", got)
	}
}

func TestRunCycle_AnAdoptionAfterTheReleaseWithoutALeafServesNoFindings(t *testing.T) {
	t.Parallel()
	req := adoptWithRelease(t, 92, "", priorAttemptFindings, func(m continuation.Continuation) []Option {
		if err := os.RemoveAll(filepath.Dir(m.FindingsPath)); err != nil {
			t.Fatal(err)
		}
		return []Option{WithLeafRestorer(&fakeLeaf{runErr: errNoLeaf})}
	})

	if got := req.Context["continuation_findings"]; got != "" {
		t.Errorf("no leaf means no findings; got %q", got)
	}
}

func inheritRun(leaf LeafRestorer, workspace string, warn io.Writer) *cycleRun {
	return &cycleRun{o: &Orchestrator{leaf: leaf, stderr: warn}, cs: CycleState{WorkspacePath: workspace}}
}

func TestInheritFindings(t *testing.T) {
	t.Parallel()
	gone := filepath.Join(t.TempDir(), "gone", "audit-fail-reason.json")
	c := continuation.Continuation{Cycle: 7, FindingsPath: gone}

	t.Run("a run dir that exists is left alone", func(t *testing.T) {
		t.Parallel()
		present := continuation.Continuation{Cycle: 7, FindingsPath: filepath.Join(t.TempDir(), "audit-fail-reason.json")}
		leaf := &fakeLeaf{runErr: errNoLeaf}
		var warn bytes.Buffer
		got := inheritRun(leaf, t.TempDir(), &warn).inheritFindings(present)
		if got != present || leaf.runCycle != 0 || warn.Len() != 0 {
			t.Errorf("must not touch the leaf: got %+v cycle=%d warn=%q", got, leaf.runCycle, warn.String())
		}
	})
	t.Run("no restorer leaves the binding as it is", func(t *testing.T) {
		t.Parallel()
		if got := inheritRun(nil, t.TempDir(), &bytes.Buffer{}).inheritFindings(c); got != c {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("an empty findings path is left alone", func(t *testing.T) {
		t.Parallel()
		empty := continuation.Continuation{Cycle: 7}
		if got := inheritRun(&fakeLeaf{runErr: errNoLeaf}, t.TempDir(), &bytes.Buffer{}).inheritFindings(empty); got != empty {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("a refusal warns loudly and keeps the binding", func(t *testing.T) {
		t.Parallel()
		leaf := &fakeLeaf{runErr: errNoLeaf}
		var warn bytes.Buffer
		got := inheritRun(leaf, t.TempDir(), &warn).inheritFindings(c)
		if got != c || leaf.runCycle != 7 || !strings.Contains(warn.String(), "WARN") {
			t.Errorf("got %+v cycle=%d warn=%q", got, leaf.runCycle, warn.String())
		}
	})
	t.Run("a restore repoints the findings into the new workspace", func(t *testing.T) {
		t.Parallel()
		leaf := &fakeLeaf{dir: t.TempDir()}
		if err := os.WriteFile(filepath.Join(leaf.dir, "audit-fail-reason.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		dest := t.TempDir()
		got := inheritRun(leaf, dest, &bytes.Buffer{}).inheritFindings(c)
		if want := filepath.Join(dest, "inherited-cycle-7", "audit-fail-reason.json"); got.FindingsPath != want {
			t.Errorf("FindingsPath = %q, want %q", got.FindingsPath, want)
		}
	})
	t.Run("a file of the current cycle is never overwritten", func(t *testing.T) {
		t.Parallel()
		leaf := &fakeLeaf{dir: t.TempDir()}
		for _, name := range []string{"audit-fail-reason.json", "acs-verdict.json"} {
			if err := os.WriteFile(filepath.Join(leaf.dir, name), []byte("prior"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		dest := t.TempDir()
		for _, name := range []string{"audit-fail-reason.json", "acs-verdict.json"} {
			if err := os.WriteFile(filepath.Join(dest, name), []byte("current"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		inheritRun(leaf, dest, &bytes.Buffer{}).inheritFindings(c)
		for _, name := range []string{"audit-fail-reason.json", "acs-verdict.json"} {
			body, err := os.ReadFile(filepath.Join(dest, name))
			if err != nil || string(body) != "current" {
				t.Errorf("%s = %q err=%v, want the current cycle file untouched", name, body, err)
			}
		}
		if body, err := os.ReadFile(filepath.Join(dest, "inherited-cycle-7", "acs-verdict.json")); err != nil || string(body) != "prior" {
			t.Errorf("prior verdict = %q err=%v, want it under the inherited dir", body, err)
		}
	})
	t.Run("a leaf without the findings file warns and keeps the binding", func(t *testing.T) {
		t.Parallel()
		leaf := &fakeLeaf{dir: t.TempDir()}
		if err := os.WriteFile(filepath.Join(leaf.dir, "acs-verdict.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		var warn bytes.Buffer
		got := inheritRun(leaf, t.TempDir(), &warn).inheritFindings(c)
		if got != c || !strings.Contains(warn.String(), "no findings") {
			t.Errorf("got %+v warn=%q", got, warn.String())
		}
	})
}

func TestRebuildMissingWorktree(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "wt")

	t.Run("a worktree that exists is left alone", func(t *testing.T) {
		t.Parallel()
		leaf := &fakeLeaf{treeErr: errNoLeaf}
		if err := rebuildMissingWorktree(leaf, t.TempDir(), 5); err != nil || leaf.treeTarget != "" {
			t.Errorf("err=%v target=%q", err, leaf.treeTarget)
		}
	})
	t.Run("a cycle without a worktree is left alone", func(t *testing.T) {
		t.Parallel()
		if err := rebuildMissingWorktree(nil, "", 5); err != nil {
			t.Error(err)
		}
	})
	t.Run("a gone worktree is rebuilt from the leaf of the cycle", func(t *testing.T) {
		t.Parallel()
		leaf := &fakeLeaf{}
		if err := rebuildMissingWorktree(leaf, missing, 5); err != nil || leaf.treeCycle != 5 || leaf.treeTarget != missing {
			t.Errorf("err=%v cycle=%d target=%q", err, leaf.treeCycle, leaf.treeTarget)
		}
	})
	t.Run("no restorer leaves the resume as it was", func(t *testing.T) {
		t.Parallel()
		if err := rebuildMissingWorktree(nil, missing, 5); err != nil {
			t.Error(err)
		}
	})
	t.Run("an absent leaf fails loudly", func(t *testing.T) {
		t.Parallel()
		err := rebuildMissingWorktree(&fakeLeaf{treeErr: errNoLeaf}, missing, 5)
		if !errors.Is(err, ErrWorktreeGone) || !errors.Is(err, errNoLeaf) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestRunCycleFromPhase_AResumeAfterTheReleaseRebuildsTheWorktreeFromTheLeaf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		treeErr error
		wantErr bool
	}{
		{"a leaf rebuilds the worktree", nil, false},
		{"an absent leaf stops the resume", errNoLeaf, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wt := filepath.Join(t.TempDir(), "gone-worktree")
			st := &fakeStorage{
				state:      State{LastCycleNumber: 9},
				cycleState: CycleState{CycleID: 9, WorkspacePath: t.TempDir(), ActiveWorktree: wt},
			}
			leaf := &fakeLeaf{treeErr: tc.treeErr}
			o := NewOrchestrator(st, &fakeLedger{}, buildRunners(nil), WithLeafRestorer(leaf))
			_, err := o.RunCycleFromPhase(context.Background(), CycleRequest{ProjectRoot: t.TempDir()},
				&ResumePoint{Phase: string(PhaseAudit), CycleID: 9})
			if leaf.treeCycle != 9 || leaf.treeTarget != wt {
				t.Errorf("the leaf was asked for cycle %d into %q, want cycle 9 into %q", leaf.treeCycle, leaf.treeTarget, wt)
			}
			if tc.wantErr != errors.Is(err, ErrWorktreeGone) {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestRunCycleFromPhase_TheLeafKeyIsTheCheckpointCycleNotTheHostHighestCycle(t *testing.T) {
	t.Parallel()
	wt := filepath.Join(t.TempDir(), "gone-worktree")
	st := &fakeStorage{
		state:      State{LastCycleNumber: 12},
		cycleState: CycleState{CycleID: 9, WorkspacePath: t.TempDir(), ActiveWorktree: wt},
	}
	leaf := &fakeLeaf{}
	o := NewOrchestrator(st, &fakeLedger{}, buildRunners(nil), WithLeafRestorer(leaf))
	_, _ = o.RunCycleFromPhase(context.Background(), CycleRequest{ProjectRoot: t.TempDir()},
		&ResumePoint{Phase: string(PhaseAudit), CycleID: 9})
	if leaf.treeCycle != 9 || leaf.treeTarget != wt {
		t.Errorf("the leaf was asked for cycle %d into %q, want the checkpoint cycle 9 into %q", leaf.treeCycle, leaf.treeTarget, wt)
	}
}

func TestRunCycle_ASettledBindingWhoseRunDirIsGoneGetsTheFindingsFromTheLeaf(t *testing.T) {
	t.Parallel()
	root, _ := initContinuationRepo(t, 1091)
	leaf := &fakeLeaf{dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(leaf.dir, cyclefacts.FailReasonFile), []byte(priorAttemptFindings), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := continuation.Continuation{Cycle: 77, FindingsPath: filepath.Join(t.TempDir(), "gone", cyclefacts.FailReasonFile)}
	runners := buildRunners(nil)
	build := runners[PhaseBuild].(*fakeRunner)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, runners,
		WithContinuationResolver(func(string, int, []string) *continuation.Continuation { return nil }),
		WithBindingSettler(func(int, string) *continuation.Continuation { return &gone }),
		WithLeafRestorer(leaf))

	if _, err := o.RunCycle(context.Background(), CycleRequest{ProjectRoot: root, GoalHash: "g"}); err != nil {
		t.Fatalf("RunCycle: %v", err)
	}
	if got := build.requests[0].Context["continuation_findings"]; !strings.Contains(got, "EGPS red_count=1") || leaf.runCycle != 77 {
		t.Errorf("findings = %q, leaf cycle = %d", got, leaf.runCycle)
	}
}

func TestLoadResumeState_AGoneWorktreeWithALeafResumes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		cycle   int
		hasLeaf func(int) bool
		wantErr bool
	}{
		{"a leaf of the cycle", 3, func(c int) bool { return c == 3 }, false},
		{"a leaf of another cycle only", 4, func(c int) bool { return c == 3 }, true},
		{"no leaf", 3, func(int) bool { return false }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			evolveDir := filepath.Join(tmp, ".evolve")
			writeStateFile(t, evolveDir, map[string]any{
				"cycle_id": tc.cycle,
				"checkpoint": map[string]any{
					"enabled": true, "resumeFromPhase": "audit", "worktreePath": "/tmp/gone-worktree",
				},
			})
			var log bytes.Buffer
			rp, err := LoadResumeState(context.Background(), tmp, evolveDir, ResumeOptions{
				PathExists: func(string) bool { return false }, HasLeaf: tc.hasLeaf, Log: &log,
			})
			if tc.wantErr {
				if !errors.Is(err, ErrStaleCheckpoint) {
					t.Errorf("err = %v, want ErrStaleCheckpoint", err)
				}
				return
			}
			if err != nil || rp.Phase != "audit" || !strings.Contains(log.String(), "archive leaf of cycle 3") {
				t.Errorf("rp=%+v err=%v log=%q", rp, err, log.String())
			}
		})
	}
}
