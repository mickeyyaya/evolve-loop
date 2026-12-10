package treestate

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func TestPinned_DiffRunsWithOptionalLocksOff(t *testing.T) {
	var seen []string
	run := func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		seen = env
		return 0, nil
	}
	if _, err := Pinned(context.Background(), run, t.TempDir(), []string{"GIT_OPTIONAL_LOCKS=1"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(seen, "GIT_OPTIONAL_LOCKS=0") || slices.Contains(seen, "GIT_OPTIONAL_LOCKS=1") {
		t.Errorf("env = %v", seen)
	}
}

func TestPinnedAndBetween_OnARealStatDirtyRepoLeaveTheIndexAndLockAlone(t *testing.T) {
	calls := map[string]func(ctx context.Context, dir string, env []string) (string, error){
		"Pinned": func(ctx context.Context, dir string, env []string) (string, error) {
			return Pinned(ctx, sysexec.DefaultRunner, dir, env)
		},
		"Between": func(ctx context.Context, dir string, env []string) (string, error) {
			return Between(ctx, sysexec.DefaultRunner, dir, env, "HEAD~1", "HEAD")
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			r := gittest.Fixture(t)
			file := filepath.Join(r.Dir, "tracked.txt")
			for _, body := range []string{"one\n", "two\n"} {
				if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
				r.Git("add", "tracked.txt")
				r.Git("commit", "-q", "-m", "base")
			}
			past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(file, past, past); err != nil {
				t.Fatal(err)
			}
			index := filepath.Join(r.Dir, ".git", "index")
			beforeInfo, err := os.Stat(index)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			env := append(os.Environ(), "GIT_OPTIONAL_LOCKS=1")
			if _, err := call(context.Background(), r.Dir, env); err != nil {
				t.Fatal(err)
			}
			afterInfo, err := os.Stat(index)
			if err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
				t.Fatal("the call rewrote the index")
			}
			if _, err := os.Stat(index + ".lock"); err == nil {
				t.Fatal("the call left index.lock behind")
			}
		})
	}
}
