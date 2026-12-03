package ship

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

var staleLockNow = time.Date(2026, 12, 3, 3, 10, 0, 0, time.UTC)

type staleLockFixture struct {
	ship    *worktreeShip
	center  *signalcenter.Center
	lock    string
	heldFor *[]string
}

func newStaleLockFixture(t *testing.T, lockAge time.Duration, held bool) *staleLockFixture {
	t.Helper()
	repo := gittest.Fixture(t)
	mustWrite(t, filepath.Join(repo.Dir, "a.txt"), "one\n")
	repo.Git("add", "a.txt")
	repo.Git("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "seed")
	mustWrite(t, filepath.Join(repo.Dir, "a.txt"), "two\n")

	lock := filepath.Join(repo.Git("rev-parse", "--absolute-git-dir"), "index.lock")
	mustWrite(t, lock, "")
	mtime := staleLockNow.Add(-lockAge)
	if err := os.Chtimes(lock, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	var asked []string
	center := signalcenter.New()
	opts := &Options{
		ProjectRoot: repo.Dir,
		Stderr:      io.Discard,
		Signals:     center,
		NowFn:       func() Now { return Now{Unix: staleLockNow.Unix()} },
		lockHolder: func(_ context.Context, path string) bool {
			asked = append(asked, path)
			return held
		},
	}
	return &staleLockFixture{
		ship:    newWorktreeShip(context.Background(), opts, &RunResult{}, "main", repo.Dir),
		center:  center,
		lock:    lock,
		heldFor: &asked,
	}
}

func (f *staleLockFixture) cleared() []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range f.center.Recent() {
		if e.Code == CodeStaleIndexLockCleared {
			out = append(out, e)
		}
	}
	return out
}

func (f *staleLockFixture) writeLock(t *testing.T, content string, age time.Duration) {
	t.Helper()
	mustWrite(t, f.lock, content)
	mtime := staleLockNow.Add(-age)
	if err := os.Chtimes(f.lock, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func (f *staleLockFixture) lockExists() bool {
	_, err := os.Stat(f.lock)
	return err == nil
}

func TestStageTrackedEdits_AStaleUnheldIndexLockIsRemovedAndTheStageSucceeds(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 10*time.Minute, false)

	if err := f.ship.stageTrackedEdits(); err != nil {
		t.Fatalf("a stale unheld lock must not fail the stage: %v", err)
	}

	if f.lockExists() {
		t.Fatal("the stale index.lock was kept")
	}
	out, err := captureGitOutputAtDir(context.Background(), f.ship.opts, f.ship.worktree, "diff", "--cached", "--name-only")
	if err != nil || strings.TrimSpace(out) != "a.txt" {
		t.Fatalf("staged = %q, err %v; want a.txt", out, err)
	}
	if len(*f.heldFor) != 1 || (*f.heldFor)[0] != f.lock {
		t.Fatalf("held check asked for %v, want [%s]", *f.heldFor, f.lock)
	}
}

func TestStageTrackedEdits_AHeldIndexLockIsKeptAndTheStageFails(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 10*time.Minute, true)

	err := f.ship.stageTrackedEdits()

	wantShipErr(t, err, core.CodeGitStageFailed, core.ShipClassTransient, "git add failed")
	if !f.lockExists() {
		t.Fatal("a lock a process holds was removed")
	}
	if got := f.cleared(); len(got) != 0 {
		t.Fatalf("a kept lock emitted %d clear signal(s)", len(got))
	}
}

func TestStageTrackedEdits_AFreshIndexLockIsKeptWithoutAskingWhoHoldsIt(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 2*time.Minute-time.Second, false)

	err := f.ship.stageTrackedEdits()

	wantShipErr(t, err, core.CodeGitStageFailed, core.ShipClassTransient, "git add failed")
	if !f.lockExists() {
		t.Fatal("a fresh lock was removed")
	}
	if len(*f.heldFor) != 0 {
		t.Fatalf("a fresh lock asked who holds it: %v", *f.heldFor)
	}
	if got := f.cleared(); len(got) != 0 {
		t.Fatalf("a kept lock emitted %d clear signal(s)", len(got))
	}
}

func TestStageTrackedEdits_ALockExactlyAtTheMinimumAgeIsRemoved(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 2*time.Minute, false)

	if err := f.ship.stageTrackedEdits(); err != nil {
		t.Fatalf("a lock of exactly the minimum age is stale: %v", err)
	}

	if f.lockExists() {
		t.Fatal("a lock of exactly 2 minutes was kept")
	}
}

func TestStageTrackedEdits_TheClearedLockSignalCarriesPathSizeAndAge(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 10*time.Minute, false)
	f.ship.opts.CycleID = 2748
	f.ship.opts.RunID = "run-17"
	f.writeLock(t, "seventeen bytes!!", 10*time.Minute)

	if err := f.ship.stageTrackedEdits(); err != nil {
		t.Fatal(err)
	}

	got := f.cleared()
	if len(got) != 1 {
		t.Fatalf("clear signals = %d, want 1", len(got))
	}
	want := map[string]string{"path": f.lock, "size_bytes": "17", "age_seconds": strconv.Itoa(600)}
	for k, v := range want {
		if got[0].Fields[k] != v {
			t.Errorf("fields[%s] = %q, want %q (all %v)", k, got[0].Fields[k], v, got[0].Fields)
		}
	}
	if got[0].Severity != signalcenter.SeverityWarn {
		t.Errorf("severity = %v, want warn", got[0].Severity)
	}
	if got[0].Cycle != 2748 || got[0].RunID != "run-17" || got[0].Kind != signalcenter.KindShipWarning ||
		got[0].Module != signalcenter.ModuleShip || got[0].Origin != "clearStaleIndexLock" || got[0].Phase != "ship" {
		t.Errorf("identity = cycle %d run %q kind %v module %v origin %q phase %q", got[0].Cycle, got[0].RunID, got[0].Kind, got[0].Module, got[0].Origin, got[0].Phase)
	}
}

func TestSameLockFile_EachChangedAttributeAloneMakesTheLockADifferentLock(t *testing.T) {
	t.Parallel()
	stamp := time.Date(2026, 12, 3, 3, 3, 3, 0, time.UTC)
	lstat := func(t *testing.T, path string) os.FileInfo {
		t.Helper()
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	lockAt := func(t *testing.T, body string) (string, os.FileInfo) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "index.lock")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		return path, lstat(t, path)
	}
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, path string) os.FileInfo
		want   bool
	}{
		{"nothing changed", func(t *testing.T, path string) os.FileInfo { return lstat(t, path) }, true},
		{"another inode with the same mtime and size", func(t *testing.T, path string) os.FileInfo {
			other, _ := lockAt(t, "ab")
			return lstat(t, other)
		}, false},
		{"the same inode with a new mtime and the same size", func(t *testing.T, path string) os.FileInfo {
			if err := os.Chtimes(path, stamp, stamp.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			return lstat(t, path)
		}, false},
		{"the same inode with the same mtime and a new size", func(t *testing.T, path string) os.FileInfo {
			if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			return lstat(t, path)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path, before := lockAt(t, "ab")
			after := tc.change(t, path)
			if got := sameLockFile(before, after); got != tc.want {
				t.Errorf("sameLockFile = %v, want %v (size %d -> %d, mtime %v -> %v)", got, tc.want, before.Size(), after.Size(), before.ModTime(), after.ModTime())
			}
		})
	}
}

func TestClearStaleIndexLock_ALockReplacedDuringTheHolderCheckSurvives(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 10*time.Minute, false)
	f.ship.opts.lockHolder = func(_ context.Context, path string) bool {
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
		mustWrite(t, path, "a live git lock")
		return false
	}

	f.ship.clearStaleIndexLock()

	if !f.lockExists() {
		t.Fatal("a lock replaced during the holder check was removed")
	}
	if got := f.cleared(); len(got) != 0 {
		t.Fatalf("a kept lock emitted %d clear signal(s)", len(got))
	}
	if !containsLog(*f.ship.result, "changed while") {
		t.Fatalf("logs = %v", f.ship.result.Logs)
	}
}

func TestClearStaleIndexLock_ALockThatIsNotARegularFileIsNeverRemoved(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"directory", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := newStaleLockFixture(t, 10*time.Minute, false)
			if err := os.Remove(f.lock); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(t.TempDir(), "target")
			mustWrite(t, target, "")
			if kind == "directory" {
				if err := os.Mkdir(f.lock, 0o755); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Symlink(target, f.lock); err != nil {
				t.Fatal(err)
			}
			old := staleLockNow.Add(-time.Hour)
			if err := os.Chtimes(target, old, old); err != nil {
				t.Fatal(err)
			}

			f.ship.clearStaleIndexLock()

			if _, err := os.Lstat(f.lock); err != nil {
				t.Fatalf("a %s lock entry was removed: %v", kind, err)
			}
			if len(*f.heldFor) != 0 || len(f.cleared()) != 0 {
				t.Fatalf("asked %v, signals %d; want neither", *f.heldFor, len(f.cleared()))
			}
			if !containsLog(*f.ship.result, "not a regular file") {
				t.Fatalf("logs = %v", f.ship.result.Logs)
			}
		})
	}
}

func TestClearStaleIndexLock_ABadGitDirIsLoggedAndTouchesNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, gitDir string }{
		{"empty", ""},
		{"relative", "some/where/.git"},
		{"multi line", "/a/.git\n/b/.git\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := &Options{
				ProjectRoot: t.TempDir(),
				Stderr:      io.Discard,
				Runner: func(_ context.Context, _, _ string, _, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
					_, _ = io.WriteString(stdout, tc.gitDir)
					return 0, nil
				},
				lockHolder: func(context.Context, string) bool { t.Error("held check ran on a bad gitdir"); return false },
			}
			res := &RunResult{}

			newWorktreeShip(context.Background(), opts, res, "main", t.TempDir()).clearStaleIndexLock()

			if !containsLog(*res, "gitdir of the worktree is not one absolute path") {
				t.Fatalf("logs = %v", res.Logs)
			}
		})
	}
}

func TestStageTrackedEdits_NoLockMeansNoHeldCheckAndNoSignal(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 10*time.Minute, false)
	if err := os.Remove(f.lock); err != nil {
		t.Fatal(err)
	}

	if err := f.ship.stageTrackedEdits(); err != nil {
		t.Fatal(err)
	}

	if len(*f.heldFor) != 0 || len(f.cleared()) != 0 {
		t.Fatalf("asked %v, signals %d; want neither", *f.heldFor, len(f.cleared()))
	}
}

func TestStageTrackedEdits_ALinkedWorktreeLockIsFoundThroughGitDirNotAPathGuess(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	mustWrite(t, filepath.Join(repo.Dir, "a.txt"), "one\n")
	repo.Git("add", "a.txt")
	repo.Git("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "seed")
	wt := filepath.Join(t.TempDir(), "linked")
	repo.Git("worktree", "add", "-q", "-b", "lane", wt)
	mustWrite(t, filepath.Join(wt, "a.txt"), "two\n")
	gitDir := strings.TrimSpace(repo.Git("-C", wt, "rev-parse", "--absolute-git-dir"))
	lock := filepath.Join(gitDir, "index.lock")
	mustWrite(t, lock, "")
	old := staleLockNow.Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	opts := &Options{
		ProjectRoot: repo.Dir,
		Stderr:      io.Discard,
		NowFn:       func() Now { return Now{Unix: staleLockNow.Unix()} },
		lockHolder:  func(context.Context, string) bool { return false },
	}

	err := newWorktreeShip(context.Background(), opts, &RunResult{}, "main", wt).stageTrackedEdits()

	if err != nil {
		t.Fatalf("stage in a linked worktree: %v", err)
	}
	if _, statErr := os.Stat(lock); statErr == nil {
		t.Fatal("the linked worktree's stale lock was kept")
	}
}

func TestClearStaleIndexLock_AnUnresolvableGitDirIsLoggedAndTouchesNothing(t *testing.T) {
	t.Parallel()
	opts := &Options{
		ProjectRoot: t.TempDir(),
		Stderr:      io.Discard,
		lockHolder:  func(context.Context, string) bool { t.Error("held check ran without a gitdir"); return false },
	}
	res := &RunResult{}

	newWorktreeShip(context.Background(), opts, res, "main", t.TempDir()).clearStaleIndexLock()

	if !containsLog(*res, "gitdir of the worktree not resolved") {
		t.Fatalf("logs = %v", res.Logs)
	}
}

func TestClearStaleIndexLock_ALockThatCannotBeRemovedIsLoggedAndNotSignalled(t *testing.T) {
	t.Parallel()
	f := newStaleLockFixture(t, 10*time.Minute, false)
	gitDir := filepath.Dir(f.lock)
	if err := os.Chmod(gitDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(gitDir, 0o700) })

	f.ship.clearStaleIndexLock()

	if !containsLog(*f.ship.result, "stale index.lock not removed") {
		t.Fatalf("logs = %v", f.ship.result.Logs)
	}
	if got := f.cleared(); len(got) != 0 {
		t.Fatalf("a failed removal emitted %d clear signal(s)", len(got))
	}
}

func TestIndexLockHeld_DefaultAsksLsofAndKeepsTheLockOnAnyDoubt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		exit   int
		out    string
		runErr error
		want   bool
	}{
		{"lsof names a holder", 0, "4242\n", nil, true},
		{"lsof finds no holder", 1, "", nil, false},
		{"lsof cannot run", 0, "", io.ErrClosedPipe, true},
		{"exit 1 with a runner error", 1, "", io.ErrClosedPipe, true},
		{"lsof fails with an unexpected exit", 2, "", nil, true},
		{"exit 0 with no output", 0, "", nil, true},
		{"exit -1 with no output", -1, "", nil, true},
		{"exit 1 with a pid", 1, "4242\n", nil, true},
		{"exit 3 with no output", 3, "", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var gotName string
			var gotArgs []string
			opts := &Options{Runner: func(_ context.Context, name, _ string, args, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
				gotName, gotArgs = name, args
				_, _ = io.WriteString(stdout, tc.out)
				return tc.exit, tc.runErr
			}}

			held := opts.indexLockHeld(context.Background(), "/x/index.lock")

			if held != tc.want {
				t.Fatalf("held = %v, want %v", held, tc.want)
			}
			if gotName != "lsof" || !slices.Equal(gotArgs, []string{"-t", "--", "/x/index.lock"}) {
				t.Fatalf("ran %s %v", gotName, gotArgs)
			}
		})
	}
}

func TestIndexLockHeld_RealLsofSeesAnOpenFileAndNotAClosedOne(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Fatalf("the stale index.lock clear asks lsof who holds a lock, and lsof is not on PATH: %v", err)
	}
	path := filepath.Join(t.TempDir(), "index.lock")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	opts := &Options{ProjectRoot: t.TempDir()}

	if !opts.indexLockHeld(context.Background(), path) {
		t.Error("an open file counted as unheld")
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if opts.indexLockHeld(context.Background(), path) {
		t.Error("a closed file counted as held")
	}
}
