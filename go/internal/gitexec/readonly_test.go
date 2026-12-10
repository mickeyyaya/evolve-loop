package gitexec_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func statDirtyIndexRepo(t *testing.T) (*gittest.Repo, string) {
	t.Helper()
	t.Setenv("GIT_OPTIONAL_LOCKS", "")
	if err := os.Unsetenv("GIT_OPTIONAL_LOCKS"); err != nil {
		t.Fatal(err)
	}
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
	return r, filepath.Join(r.Dir, ".git", "index")
}

func TestDefault_StatusLeavesTheStatDirtyIndexUntouched(t *testing.T) {
	statusLeavesTheIndexUntouched(t, "Default", gitexec.Default)
}

func TestReadOnly_StatusLeavesTheStatDirtyIndexUntouched(t *testing.T) {
	statusLeavesTheIndexUntouched(t, "ReadOnly", gitexec.ReadOnly)
}

func statusLeavesTheIndexUntouched(t *testing.T, name string, build func(string) gitexec.Git) {
	t.Helper()
	r, index := statDirtyIndexRepo(t)
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	g := build(r.Dir)
	if g.Dir != r.Dir {
		t.Fatalf("%s Dir = %q, want %q", name, g.Dir, r.Dir)
	}
	out, err := g.Output(context.Background(), "status", "--porcelain")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if out != "A  tracked.txt" {
		t.Errorf("status = %q, want the staged file", out)
	}
	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("a read-only status rewrote the index, so it took index.lock")
	}
}

func TestReadOnly_DefaultStatusRewritesTheSameIndex(t *testing.T) {
	r, index := statDirtyIndexRepo(t)
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	cmd := sysexec.Command(context.Background(), "git", "-C", r.Dir, "status", "--porcelain")
	cmd.Env = os.Environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, after) {
		t.Error("the fixture index must be rewritten by a default status, or the read-only test is vacuous")
	}
}
