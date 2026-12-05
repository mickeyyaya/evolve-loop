package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
)

func causeWorktree(t *testing.T, makefile string) string {
	t.Helper()
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "go", "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}
	return wt
}

func TestComposedGatesTo_SetsCauseForExitAndPanicTimeout(t *testing.T) {
	t.Parallel()
	dumpLines := strings.Repeat("goroutine 1 [running]:\\n", 30)
	wt := causeWorktree(t, "build:\n\t@true\n"+
		"test:\n\t@exit 1\n"+
		"test-acs-durable:\n\t@printf 'panic: test timed out after 10m0s\\n"+dumpLines+"'; exit 1\n"+
		"apicover-enforce:\n\t@printf 'panic: test timed out after 10m0s'\n\t@exit 1\n")

	results := composedGatesTo(&bytes.Buffer{})(context.Background(), wt)

	if results["test"].Status != "fail" || results["test"].Cause != ciparity.CauseExit {
		t.Errorf("test = %+v, want fail with cause exit", results["test"])
	}
	if results["acs"].Status != "fail" || results["acs"].Cause != ciparity.CauseTimeout {
		t.Errorf("acs = %+v, want fail with cause timeout past a 20-line dump", results["acs"])
	}
	if results["apicover"].Status != "fail" || results["apicover"].Cause != ciparity.CauseTimeout {
		t.Errorf("apicover = %+v, want fail with cause timeout on trailing line", results["apicover"])
	}
	missing := ciparity.MissingComposedGates(ciparity.GateStatuses(results))
	if !reflect.DeepEqual(missing, []string{"test", "acs", "apicover"}) {
		t.Errorf("MissingComposedGates = %v", missing)
	}
}

func TestComposedGatesTo_SetsCauseForDeadlineAndCancel(t *testing.T) {
	t.Parallel()
	wt := causeWorktree(t, "build:\n\t@sleep 5\ntest:\n\t@true\ntest-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n")

	deadlineCtx, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	if got := composedGatesTo(&bytes.Buffer{})(deadlineCtx, wt)["compile"]; got.Status != "fail" || got.Cause != ciparity.CauseTimeout {
		t.Errorf("deadline compile = %+v, want fail with cause timeout", got)
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := composedGatesTo(&bytes.Buffer{})(canceledCtx, wt)["compile"]; got.Status != "fail" || got.Cause != ciparity.CauseCancelled {
		t.Errorf("cancelled compile = %+v, want fail with cause cancelled", got)
	}
}

func TestComposedGatesTo_SetsStartCauseWhenBinaryMissing(t *testing.T) {
	wt := causeWorktree(t, "build:\n\t@true\ntest:\n\t@true\ntest-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n")
	t.Setenv("PATH", t.TempDir())

	results := composedGatesTo(&bytes.Buffer{})(context.Background(), wt)

	for _, g := range ciparity.RequiredComposedGates {
		if results[g].Status != "fail" || results[g].Cause != ciparity.CauseStart {
			t.Errorf("%s = %+v, want fail with cause start", g, results[g])
		}
	}
	if missing := ciparity.MissingComposedGates(ciparity.GateStatuses(results)); !reflect.DeepEqual(missing, ciparity.RequiredComposedGates) {
		t.Errorf("MissingComposedGates = %v, want all gates", missing)
	}
}
