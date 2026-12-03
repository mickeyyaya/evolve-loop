package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

type failingLogFile struct {
	writes   int
	closeErr error
}

func (f *failingLogFile) Write([]byte) (int, error) {
	f.writes++
	return 0, errors.New("no space left on device")
}

func (f *failingLogFile) Close() error { return f.closeErr }

type flushOnCloseFile struct {
	path string
	buf  bytes.Buffer
}

func (f *flushOnCloseFile) Write(p []byte) (int, error) { return f.buf.Write(p) }

func (f *flushOnCloseFile) Close() error { return os.WriteFile(f.path, f.buf.Bytes(), 0o644) }

func gateRunWithLog(worktree string, log io.Writer, gateLog *composedGateLog) composedGateRun {
	return composedGateRun{
		log: log, worktree: worktree, tailCuts: map[string]bool{},
		openLog: func(context.Context, io.Writer, string) *composedGateLog { return gateLog },
	}
}

func TestComposedGateLog_AFailedWriteIsLoggedOnceAndNeverReturnedToTheCopy(t *testing.T) {
	t.Parallel()
	var run bytes.Buffer
	file := &failingLogFile{}
	gateLog := &composedGateLog{file: file, run: &run, gate: "test"}

	n1, err1 := gateLog.Write([]byte("first"))
	n2, err2 := gateLog.Write([]byte("second chunk"))

	if n1 != 5 || err1 != nil || n2 != 12 || err2 != nil {
		t.Errorf("writes = (%d, %v) and (%d, %v), want the full length and no error", n1, err1, n2, err2)
	}
	if file.writes != 1 {
		t.Errorf("file writes = %d, want 1: no write after the first failure", file.writes)
	}
	if got := strings.Count(run.String(), "composed-tree gate test log not written"); got != 1 {
		t.Errorf("run log = %q, want the write failure reported once, got %d", run.String(), got)
	}
	if !gateLog.failed {
		t.Error("the log is not marked failed")
	}
}

func TestComposedGateLog_AFailedCloseMarksTheLogFailedSoTheTailIsUsed(t *testing.T) {
	t.Parallel()
	var run bytes.Buffer
	path := filepath.Join(t.TempDir(), "gate.log")
	if err := os.WriteFile(path, []byte("FAIL\texample.com/m/stale\t0.1s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tail := newTailWriter(1024)
	if _, err := tail.Write([]byte("FAIL\texample.com/m/tail\t0.1s\n")); err != nil {
		t.Fatal(err)
	}
	gateLog := &composedGateLog{file: &failingLogFile{closeErr: errors.New("flush failed")}, path: path, run: &run, gate: "test"}

	gateLog.close()

	if got := gateLog.output(tail); got != tail.String() {
		t.Errorf("output = %q, want the tail after a failed close", got)
	}
	if !strings.Contains(run.String(), "flush failed") {
		t.Errorf("run log = %q, want the close error reported", run.String())
	}
}

func TestComposedGatesTo_AFailingLogWriteNeverFailsAGreenGate(t *testing.T) {
	t.Parallel()
	worktree := gateLogWorktree(t, "\t@echo ok example.com/m/p\n")
	var run bytes.Buffer
	gateLog := &composedGateLog{file: &failingLogFile{}, path: filepath.Join(t.TempDir(), "gate.log"), run: &run, gate: "test"}

	outcome := gateRunWithLog(worktree, &run, gateLog).gate(context.Background(), composedGateSpec{name: "test", target: "test"})

	if outcome.Status != "pass" {
		t.Errorf("outcome = %+v, want a pass: a log write failure must not fail the gate", outcome)
	}
}

func TestComposedGatesTo_AFailingLogWriteKeepsTheTailAndNamesTheRedFromIt(t *testing.T) {
	t.Parallel()
	worktree := gateLogWorktree(t, "\t@echo before-red; printf -- '--- FAIL: TestX (0.00s)\\nFAIL\\nFAIL\\texample.com/m/p\\t0.1s\\n'; exit 1\n")
	var run bytes.Buffer
	path := filepath.Join(t.TempDir(), "gate.log")
	if err := os.WriteFile(path, []byte("FAIL\texample.com/m/truncated\t0.1s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gateLog := &composedGateLog{file: &failingLogFile{}, path: path, run: &run, gate: "test"}

	outcome := gateRunWithLog(worktree, &run, gateLog).gate(context.Background(), composedGateSpec{name: "test", target: "test"})

	if outcome.Status != "fail" || !strings.Contains(outcome.Tail, "before-red") || !strings.Contains(outcome.Tail, "FAIL\texample.com/m/p") {
		t.Errorf("outcome = %+v, want a fail with the whole output in the tail", outcome)
	}
	if pkgs := outcome.Reds.Packages; len(pkgs) != 1 || pkgs[0] != "example.com/m/p" {
		t.Errorf("red packages = %v, want [example.com/m/p] from the tail, not the truncated log", pkgs)
	}
	if got := strings.Count(run.String(), "log not written"); got != 1 {
		t.Errorf("run log = %q, want the write failure reported once, got %d", run.String(), got)
	}
}

func TestComposedGatesTo_TheLogIsClosedBeforeItIsRead(t *testing.T) {
	t.Parallel()
	worktree := gateLogWorktree(t, "\t@printf -- '--- FAIL: TestEarly (0.00s)\\nFAIL\\nFAIL\\texample.com/m/early\\t0.1s\\n'; yes filler | head -c 90000; exit 1\n")
	var run bytes.Buffer
	path := filepath.Join(t.TempDir(), "gate.log")
	gateLog := &composedGateLog{file: &flushOnCloseFile{path: path}, path: path, run: &run, gate: "test"}

	outcome := gateRunWithLog(worktree, &run, gateLog).gate(context.Background(), composedGateSpec{name: "test", target: "test"})

	if pkgs := outcome.Reds.Packages; len(pkgs) != 1 || pkgs[0] != "example.com/m/early" {
		t.Errorf("red packages = %v, want [example.com/m/early]: the log must be flushed by a close before the read", pkgs)
	}
}

func gateLogWorktree(t *testing.T, testRecipe string) string {
	t.Helper()
	worktree := t.TempDir()
	makefile := "build:\n\t@true\ntest:\n" + testRecipe + "test-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n"
	if err := os.MkdirAll(filepath.Join(worktree, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "go", "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}
	return worktree
}

func TestComposedGatesTo_ARedGateWritesItsFullOutputUnderTheCycleRunDirAndNamesTheRedPackage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	worktree := gateLogWorktree(t, "\t@printf -- '--- FAIL: TestX (0.00s)\\nFAIL\\nFAIL\\texample.com/m/p\\t0.1s\\n'; exit 1\n")
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 31})

	results := composedGatesTo(&bytes.Buffer{})(ctx, worktree)

	want := filepath.Join(root, ".evolve", "runs", "cycle-31", "composed-gate-test.log")
	if got := results["test"].LogPath; got != want {
		t.Fatalf("test LogPath = %q, want %q", got, want)
	}
	body, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("the gate log is not on disk: %v", err)
	}
	if !strings.Contains(string(body), "FAIL\texample.com/m/p") {
		t.Errorf("log = %q, want the full gate output", body)
	}
	if pkgs := results["test"].Reds.Packages; len(pkgs) != 1 || pkgs[0] != "example.com/m/p" {
		t.Errorf("red packages = %v, want [example.com/m/p]", pkgs)
	}
}

func TestComposedGatesTo_ARedPackageBeyondTheTailIsStillNamedFromTheFullLog(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	worktree := gateLogWorktree(t, "\t@printf -- '--- FAIL: TestEarly (0.00s)\\nFAIL\\nFAIL\\texample.com/m/early\\t0.1s\\n'; yes filler | head -c 90000; exit 1\n")
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 33})

	results := composedGatesTo(&bytes.Buffer{})(ctx, worktree)

	if strings.Contains(results["test"].Tail, "example.com/m/early") {
		t.Fatalf("setup: the tail still holds the red package line, so this case does not probe the full log")
	}
	if pkgs := results["test"].Reds.Packages; len(pkgs) != 1 || pkgs[0] != "example.com/m/early" {
		t.Errorf("red packages = %v, want [example.com/m/early] read from the full log", pkgs)
	}
}

func TestComposedGatesTo_AnUnreadableGateLogFallsBackToTheTailAndSaysSo(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	tail := newTailWriter(1024)
	if _, err := tail.Write([]byte("FAIL\texample.com/m/tail\t0.1s\n")); err != nil {
		t.Fatal(err)
	}

	gateLog := &composedGateLog{path: filepath.Join(t.TempDir(), "missing.log"), run: &log, gate: "test"}

	got := gateLog.output(tail)

	if got != tail.String() {
		t.Errorf("output = %q, want the tail when the log cannot be read", got)
	}
	if !strings.Contains(log.String(), "composed-tree gate test log not read") {
		t.Errorf("log = %q, want the read failure reported", log.String())
	}
}

func TestComposedGatesTo_AGreenGateWritesItsLogAndNamesNoRedPackage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	worktree := gateLogWorktree(t, "\t@echo ok example.com/m/p\n")
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 32})

	results := composedGatesTo(&bytes.Buffer{})(ctx, worktree)

	want := filepath.Join(root, ".evolve", "runs", "cycle-32", "composed-gate-test.log")
	if got := results["test"].LogPath; got != want {
		t.Fatalf("test LogPath = %q, want %q", got, want)
	}
	body, err := os.ReadFile(want)
	if err != nil || !strings.Contains(string(body), "ok example.com/m/p") {
		t.Errorf("log = %q, err = %v, want the gate output", body, err)
	}
	if pkgs := results["test"].Reds.Packages; len(pkgs) != 0 {
		t.Errorf("a green gate has red packages %v", pkgs)
	}
}

func TestComposedGatesTo_WithoutARecheckSiteNoGateLogIsWritten(t *testing.T) {
	t.Parallel()
	worktree := gateLogWorktree(t, "\t@true\n")

	results := composedGatesTo(&bytes.Buffer{})(context.Background(), worktree)

	if got := results["test"].LogPath; got != "" {
		t.Errorf("LogPath = %q, want none without a cycle run dir", got)
	}
}

func TestComposedGatesTo_ALogFileThatCannotBeOpenedIsReportedAndTheGateStillRuns(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	blocked := filepath.Join(root, ".evolve", "runs", "cycle-34", "composed-gate-test.log")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := gateLogWorktree(t, "\t@true\n")
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 34})
	var out bytes.Buffer

	results := composedGatesTo(&out)(ctx, worktree)

	if results["test"].Status != "pass" || results["test"].LogPath != "" {
		t.Errorf("test outcome = %+v, want a pass with no log", results["test"])
	}
	if !strings.Contains(out.String(), "composed-tree gate test log not written") {
		t.Errorf("output = %q, want the missing log reported", out.String())
	}
}

func TestComposedGatesTo_ALogThatCannotBeCreatedIsReportedAndTheGateStillRuns(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".evolve"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	worktree := gateLogWorktree(t, "\t@true\n")
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 33})
	var out bytes.Buffer

	results := composedGatesTo(&out)(ctx, worktree)

	if results["test"].Status != "pass" || results["test"].LogPath != "" {
		t.Errorf("test outcome = %+v, want a pass with no log", results["test"])
	}
	if !strings.Contains(out.String(), "composed-tree gate test log not written") {
		t.Errorf("output = %q, want the missing log reported", out.String())
	}
}
