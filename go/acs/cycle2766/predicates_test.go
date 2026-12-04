//go:build acs

package cycle2766

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const optionalLocksOff = "GIT_OPTIONAL_LOCKS=0"

func unsetOptionalLocks(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_OPTIONAL_LOCKS", "")
	if err := os.Unsetenv("GIT_OPTIONAL_LOCKS"); err != nil {
		t.Fatal(err)
	}
}

func statDirtyRepo(t *testing.T) *gittest.Repo {
	t.Helper()
	unsetOptionalLocks(t)
	r := gittest.Fixture(t)
	file := filepath.Join(r.Dir, "tracked.txt")
	if err := os.WriteFile(file, []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git("add", "tracked.txt")
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}
	return r
}

func indexBytes(t *testing.T, r *gittest.Repo) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func effectiveEnv(env []string) []string {
	if env == nil {
		return os.Environ()
	}
	return env
}

func killedMidRefresh(t *testing.T, lock string) sysexec.RunFunc {
	t.Helper()
	return func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		if !slices.Contains(effectiveEnv(env), optionalLocksOff) {
			if err := os.WriteFile(lock, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return -1, context.DeadlineExceeded
	}
}

func TestC2766_001_AKilledReadOnlyStatusLeavesNoStaleIndexLock(t *testing.T) {
	unsetOptionalLocks(t)
	r := gittest.Fixture(t)
	lock := filepath.Join(r.Dir, ".git", "index.lock")

	control := gitexec.Git{Dir: r.Dir, Exec: killedMidRefresh(t, lock)}
	if _, _, _, err := control.Capture(context.Background(), "status", "--porcelain"); err == nil {
		t.Fatal("the killed runner must report the kill as an error")
	}
	if !acsassert.PathExists(lock) {
		t.Fatal("control: a status killed without GIT_OPTIONAL_LOCKS=0 must leave index.lock, or the reproduction proves nothing")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}

	scan := gitexec.Git{Dir: r.Dir, Exec: killedMidRefresh(t, lock)}
	if _, err := scan.DirtyPaths(context.Background()); err == nil {
		t.Fatal("DirtyPaths must report the kill as an error")
	}
	if acsassert.PathExists(lock) {
		t.Errorf("RED: DirtyPaths killed mid-refresh left %s: it must run git status with GIT_OPTIONAL_LOCKS=0", lock)
	}
}

func TestC2766_002_DirtyPathsDoesNotRewriteTheIndex(t *testing.T) {
	r := statDirtyRepo(t)
	before := indexBytes(t, r)

	paths, err := gitexec.Default(r.Dir).DirtyPaths(context.Background())
	if err != nil {
		t.Fatalf("DirtyPaths: %v", err)
	}
	if !slices.Equal(paths, []string{"tracked.txt"}) {
		t.Fatalf("DirtyPaths = %v, want [tracked.txt]", paths)
	}
	if !bytes.Equal(before, indexBytes(t, r)) {
		t.Error("RED: DirtyPaths rewrote the index, so it took index.lock; it must be read-only")
	}
}

func TestC2766_003_AnOrdinaryStatusStillRewritesTheStatDirtyIndex(t *testing.T) {
	r := statDirtyRepo(t)
	before := indexBytes(t, r)

	if _, _, code, err := acsassert.SubprocessOutputIn(r.Dir, "git", "status", "--porcelain"); err != nil || code != 0 {
		t.Fatalf("git status exit=%d: %v", code, err)
	}
	if bytes.Equal(before, indexBytes(t, r)) {
		t.Error("control: a plain git status must refresh and rewrite this index, or the read-only assertion is vacuous")
	}
}

func TestC2766_004_DirtyPathsPassesOptionalLocksOffAndKeepsTheCallerEnvironment(t *testing.T) {
	t.Setenv("C2766_CALLER_MARK", "kept")
	var seen []string
	run := func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		seen = slices.Clone(effectiveEnv(env))
		return 0, nil
	}
	if _, err := (gitexec.Git{Dir: t.TempDir(), Exec: run}).DirtyPaths(context.Background()); err != nil {
		t.Fatalf("DirtyPaths: %v", err)
	}
	if !slices.Contains(seen, optionalLocksOff) {
		t.Errorf("RED: the runner env lacks %s", optionalLocksOff)
	}
	if !slices.Contains(seen, "C2766_CALLER_MARK=kept") {
		t.Error("the runner env dropped the caller environment")
	}
}

func TestC2766_005_DirtyPathsStillReportsEachKindOfChange(t *testing.T) {
	unsetOptionalLocks(t)
	r := gittest.Fixture(t)
	if err := os.WriteFile(filepath.Join(r.Dir, "kept.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git("add", "kept.txt")
	if err := os.WriteFile(filepath.Join(r.Dir, "fresh.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	paths, err := gitexec.Default(r.Dir).DirtyPaths(context.Background())
	if err != nil {
		t.Fatalf("DirtyPaths: %v", err)
	}
	if want := []string{"fresh.txt", "kept.txt"}; !slices.Equal(paths, want) {
		t.Errorf("DirtyPaths = %v, want %v", paths, want)
	}

	clean := gittest.Fixture(t)
	none, err := gitexec.Default(clean.Dir).DirtyPaths(context.Background())
	if err != nil || len(none) != 0 {
		t.Errorf("a clean tree: DirtyPaths = %v, %v, want none", none, err)
	}
}
