package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestComposedGatesTo_EachGateReportsItsOwnElapsedTime(t *testing.T) {
	t.Parallel()
	worktree := t.TempDir()
	makefile := "build:\n\t@true\n" +
		"test:\n\t@sleep 0.3\n" +
		"test-acs-durable:\n\t@sleep 0.3; exit 1\n" +
		"apicover-enforce:\n\t@true\n"
	if err := os.MkdirAll(filepath.Join(worktree, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "go", "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}

	results := composedGatesTo(&bytes.Buffer{})(context.Background(), worktree)

	const slow = 300 * time.Millisecond
	if results["test"].Status != "pass" || results["test"].Elapsed < slow {
		t.Errorf("test = %+v, want a pass that took at least %v", results["test"], slow)
	}
	if results["acs"].Status != "fail" || results["acs"].Elapsed < slow {
		t.Errorf("acs = %+v, want a fail that took at least %v: a red gate is timed too", results["acs"], slow)
	}
	if results["compile"].Elapsed <= 0 || results["compile"].Elapsed >= slow {
		t.Errorf("compile = %+v, want its own short time, not the time of a sibling gate", results["compile"])
	}
}
