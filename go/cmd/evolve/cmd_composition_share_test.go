package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func probingWorktree(t *testing.T, probe string) string {
	t.Helper()
	worktree := t.TempDir()
	rule := "\t@echo \"value=$$GOMAXPROCS\" > " + probe + "\n"
	makefile := "build:\n\t@true\ntest:\n" + rule + "test-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n"
	if err := os.MkdirAll(filepath.Join(worktree, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "go", "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}
	return worktree
}

func readProbe(t *testing.T, probe string) string {
	t.Helper()
	raw, err := os.ReadFile(probe)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

func TestComposedGate_AtWidthTenOnFourteenCPUsTakesTheBatchShareOfSix(t *testing.T) {
	t.Setenv("EVOLVE_FLEET_WIDTH", "10")
	t.Setenv("EVOLVE_FLEET_LIVE_WIDTH", "")
	t.Setenv("GOMAXPROCS", "")
	probe := filepath.Join(t.TempDir(), "gomaxprocs")
	worktree := probingWorktree(t, probe)
	tokens := &consoleTokens{cpus: func() int { return 14 }}

	composedGatesTokened(io.Discard, newSelectionShadow(), func(io.Writer, selectionRun) {}, tokens)(context.Background(), worktree)

	if got := readProbe(t, probe); got != "value=6" {
		t.Errorf("composed test gate env = %q, want value=6: the batch share, not the lane share of 1 at width 10", got)
	}
}

func TestComposedGate_TheRunnerOfCompositionOptionsTakesTheShareOfTheOneResolver(t *testing.T) {
	t.Setenv("EVOLVE_FLEET_WIDTH", "10")
	t.Setenv("EVOLVE_FLEET_LIVE_WIDTH", "")
	t.Setenv("GOMAXPROCS", "")
	probe := filepath.Join(t.TempDir(), "gomaxprocs")
	worktree := probingWorktree(t, probe)
	want := "value=" + strconv.Itoa((&consoleTokens{}).procs(worktree, io.Discard))

	composedGatesTo(&bytes.Buffer{})(context.Background(), worktree)

	if got := readProbe(t, probe); got != want {
		t.Errorf("production composed gate env = %q, want %q from (*consoleTokens).procs", got, want)
	}
}

func TestComposedGate_TheShareComesFromThePolicyOfTheProjectRootOfTheSite(t *testing.T) {
	t.Setenv("EVOLVE_FLEET_WIDTH", "10")
	t.Setenv("EVOLVE_FLEET_LIVE_WIDTH", "")
	t.Setenv("GOMAXPROCS", "")
	probe := filepath.Join(t.TempDir(), "gomaxprocs")
	worktree := probingWorktree(t, probe)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	policy := `{"gates":{"cpu_token_console":3}}`
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 5})
	tokens := &consoleTokens{cpus: func() int { return 14 }}

	composedGatesTokened(io.Discard, newSelectionShadow(), func(io.Writer, selectionRun) {}, tokens)(ctx, worktree)

	if got := readProbe(t, probe); got != "value=3" {
		t.Errorf("composed test gate env = %q, want value=3 from cpu_token_console of the site project policy", got)
	}
}

var cpuLine = regexp.MustCompile(`(?m)^cpu=(\S+)$`)

func TestComposedGate_TheGateLogRecordsGOMAXPROCSAndTheCPUOfTheRun(t *testing.T) {
	t.Setenv("EVOLVE_FLEET_WIDTH", "10")
	t.Setenv("EVOLVE_FLEET_LIVE_WIDTH", "")
	t.Setenv("GOMAXPROCS", "")
	root := t.TempDir()
	worktree := gateLogWorktree(t, cpuBurningRecipe)
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 41})
	tokens := &consoleTokens{cpus: func() int { return 14 }}

	results := composedGatesTokened(&bytes.Buffer{}, newSelectionShadow(), func(io.Writer, selectionRun) {}, tokens)(ctx, worktree)

	raw, err := os.ReadFile(results["test"].LogPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	if !strings.HasPrefix(log, "GOMAXPROCS=6\n") {
		t.Errorf("gate log = %q, want the first line GOMAXPROCS=6", log)
	}
	match := cpuLine.FindStringSubmatch(log)
	if match == nil {
		t.Fatalf("gate log = %q, want a cpu=<duration> line", log)
	}
	logged, err := time.ParseDuration(match[1])
	if err != nil {
		t.Fatalf("cpu line value %q is not a duration: %v", match[1], err)
	}
	if logged < 10*time.Millisecond || logged != results["test"].CPU {
		t.Errorf("gate log cpu = %s, want the %s the outcome reports for a CPU-burning run", logged, results["test"].CPU)
	}
}

func TestComposedGate_AGateWithNoShareLogsItAsUnset(t *testing.T) {
	t.Parallel()
	worktree := gateLogWorktree(t, "\t@true\n")
	var sink bytes.Buffer
	gateLog := &composedGateLog{file: nopWriteCloser{&sink}, run: io.Discard, gate: "test"}

	gateRunWithLog(worktree, io.Discard, gateLog).gate(context.Background(), composedGateSpec{name: "test", target: "test"})

	if !strings.HasPrefix(sink.String(), "GOMAXPROCS=unset\n") {
		t.Errorf("gate log = %q, want GOMAXPROCS=unset when no share applies", sink.String())
	}
}

func TestComposedGate_AShareOfOneCPULogsGOMAXPROCSOneNotUnset(t *testing.T) {
	t.Parallel()
	var sink bytes.Buffer
	gateLog := &composedGateLog{file: nopWriteCloser{&sink}, run: io.Discard, gate: "test"}

	gateLog.recordProcs(1)

	if sink.String() != "GOMAXPROCS=1\n" {
		t.Errorf("gate log = %q, want GOMAXPROCS=1 for a share of one CPU", sink.String())
	}
}

func TestComposedGate_ALoggedGateStillReadsThePanicTimeoutPrefixFromItsOutput(t *testing.T) {
	t.Parallel()
	worktree := gateLogWorktree(t, "\t@printf 'panic: test timed out after 10m0s\\n'; exit 1\n")
	var sink bytes.Buffer
	gateLog := &composedGateLog{file: nopWriteCloser{&sink}, run: io.Discard, gate: "test"}

	outcome := gateRunWithLog(worktree, io.Discard, gateLog).gate(context.Background(), composedGateSpec{name: "test", target: "test"})

	if outcome.Status != "fail" || outcome.Cause != ciparity.CauseTimeout {
		t.Errorf("outcome = %+v, want fail with cause timeout read from the logged output", outcome)
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
