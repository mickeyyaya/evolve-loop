package treefence

import (
	"context"
	"strings"
	"testing"
)

const existingFileRule = "an existing file of a --writable-dir DIR needs --writable"

func writerRevertDiagnostic(t *testing.T, phase string, grantDirs bool) (Outcome, string) {
	t.Helper()
	ctx := context.Background()
	dir := initRepo(t)
	write(t, dir, "src/new_test.go", "package src // builder-added, untracked\n")
	workspace := t.TempDir()
	f := Begin(ctx, dir, true).WithWorkspace(workspace)
	if grantDirs {
		f = f.WithWritableDirs("src")
	}
	write(t, dir, "src/keep.go", "package src // seat edit of an existing file\n")
	write(t, dir, "src/fresh.go", "package src // new\n")

	out := f.End(ctx)

	for _, d := range out.Diagnostics(phase) {
		if d.Severity == "warning" && strings.Contains(d.Message, RestoredMarker) {
			return out, d.Message
		}
	}
	t.Fatalf("no restored-path warning: %+v", out.Diagnostics(phase))
	return out, ""
}

func TestOutcome_AWriterThatEditedAnExistingFileOfAGrantedDirIsToldTheRuleAndTheFileAndThePatch(t *testing.T) {
	out, msg := writerRevertDiagnostic(t, "console-builder", true)

	if !out.Writer {
		t.Fatalf("a fence with a directory grant is a writer fence: %+v", out)
	}
	for _, want := range []string{"src/keep.go", existingFileRule, patchFileName} {
		if !strings.Contains(msg, want) {
			t.Errorf("warning lacks %q: %s", want, msg)
		}
	}
	if strings.Contains(msg, "read-only phase") {
		t.Errorf("a writer phase must not be called read-only: %s", msg)
	}
	if strings.Contains(msg, "src/fresh.go") {
		t.Errorf("the kept new file must not be named as reverted: %s", msg)
	}
}

func TestOutcome_AReadOnlyPhaseKeepsItsReadOnlyWarningWithoutTheWritableDirRule(t *testing.T) {
	_, msg := writerRevertDiagnostic(t, "audit", false)

	if !strings.Contains(msg, "read-only phase audit wrote") || strings.Contains(msg, existingFileRule) {
		t.Errorf("a read-only phase must keep its wording and carry no writer rule: %s", msg)
	}
}
