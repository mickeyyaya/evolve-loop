package gccmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func TestGCFlagCountSuffix(t *testing.T) {
	t.Parallel()
	it := gc.WorktreeItem{Branch: "b", Action: gc.WorktreeActionFlagUnmerged}
	if got := gcFlagCountSuffix(map[string]int{gc.FlagKey(it): 3}, it); got != " count=3" {
		t.Errorf("suffix = %q", got)
	}
	if got := gcFlagCountSuffix(nil, it); got != "" {
		t.Errorf("a dry run prints no count, got %q", got)
	}
}

func TestGCRunFlagCounts_DryRunTouchesNothingAndAFailureIsReported(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	m := gc.WorktreeManifest{Items: []gc.WorktreeItem{{Branch: "b", Action: gc.WorktreeActionFlagUnmerged}}}
	var out, errb bytes.Buffer
	dry := newGCRun(context.Background(), true, &out, &errb, testDeps())
	if counts, failed := dry.flagCounts(gc.WorktreeOptions{EvolveDir: dir}, m); counts != nil || failed {
		t.Errorf("dry run counts=%v failed=%v", counts, failed)
	}
	if _, err := os.Stat(filepath.Join(dir, gc.FlagTallyFile)); err == nil {
		t.Error("a dry run wrote the tally")
	}
	if err := os.WriteFile(filepath.Join(dir, gc.FlagTallyFile), []byte("[1]"), 0o644); err != nil {
		t.Fatal(err)
	}
	live := newGCRun(context.Background(), false, &out, &errb, testDeps())
	if counts, failed := live.flagCounts(gc.WorktreeOptions{EvolveDir: dir}, m); counts != nil || !failed {
		t.Errorf("a failed tally must report: counts=%v failed=%v", counts, failed)
	}
	if !strings.Contains(errb.String(), "flag tally failed") {
		t.Errorf("stderr = %q", errb.String())
	}
}

func TestGCRunFileRepeatedFlags_ReportsFilingAndFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	it := gc.WorktreeItem{Branch: "b", Action: gc.WorktreeActionFlagUnmerged, Reason: "r"}
	m := gc.WorktreeManifest{Items: []gc.WorktreeItem{it}}
	counts := map[string]int{gc.FlagKey(it): gc.FlagRepeatThreshold}
	var out, errb bytes.Buffer
	r := newGCRun(context.Background(), false, &out, &errb, testDeps())
	if r.fileRepeatedFlags(gc.WorktreeOptions{EvolveDir: dir}, m, counts) || !strings.Contains(out.String(), "filed inbox item") {
		t.Errorf("out=%q err=%q", out.String(), errb.String())
	}
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !r.fileRepeatedFlags(gc.WorktreeOptions{EvolveDir: blocker}, m, counts) || !strings.Contains(errb.String(), "flag filing failed") {
		t.Errorf("err=%q", errb.String())
	}
}

func TestGCWorktrees_FlagsDirtyAndDetachedAndReportsPartialApplyFailure(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	repo.Write("base.txt", "b\n")
	repo.Git("add", "base.txt")
	repo.Git("commit", "-q", "-m", "base")
	repo.Git("branch", "cycle-902")
	dirtyTree := filepath.Join(repo.Dir, ".evolve", "worktrees", "cycle-901")
	repo.Git("worktree", "add", "-q", "-b", "cycle-901", dirtyTree, "main")
	if err := os.WriteFile(filepath.Join(dirtyTree, "dirty.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	evolveDir := filepath.Join(repo.Dir, ".evolve")
	opts := gc.WorktreeOptions{
		ProjectRoot:  repo.Dir,
		WorktreeBase: filepath.Join(evolveDir, "worktrees"),
		EvolveDir:    evolveDir,
		Exec: func(ctx context.Context, name, dir string, args, env []string, in io.Reader, out, errw io.Writer) (int, error) {
			if len(args) > 0 && args[0] == "branch" && args[1] == "-d" {
				return -1, errors.New("branch delete denied")
			}
			return sysexec.DefaultRunner(ctx, name, dir, args, env, in, out, errw)
		},
	}
	var stdout, stderr bytes.Buffer
	failed := newGCRun(context.Background(), false, &stdout, &stderr, testDeps()).worktrees(opts)
	if failed {
		t.Errorf("failed=%v, want false when apply fails partially with no tally failure; stderr=%q", failed, stderr.String())
	}
	if !strings.Contains(stdout.String(), "FLAG-DIRTY branch=cycle-901 path=") || !strings.Contains(stdout.String(), "workspace sweep applied") {
		t.Errorf("stdout=%q, want FLAG-DIRTY and applied summary", stdout.String())
	}
	if !strings.Contains(stderr.String(), "workspace sweep partial") {
		t.Errorf("stderr=%q, want workspace sweep partial", stderr.String())
	}
	if got := gcWorktreeItemLabel(gc.WorktreeItem{Path: "/p/cycle-1"}); got != "path=/p/cycle-1" {
		t.Errorf("gcWorktreeItemLabel path-only = %q, want path=/p/cycle-1", got)
	}
}
