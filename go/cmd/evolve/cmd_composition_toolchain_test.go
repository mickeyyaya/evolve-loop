package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

const (
	wavestartToolchain = "go version go1.27.2 darwin/arm64"
	movedHostToolchain = "go version go1.27.4 darwin/arm64"
	wavestartToolName  = "go1.27.2"
)

type movingHost struct {
	version   string
	installed []string
}

func (h *movingHost) read(_ context.Context, _ string, env []string) (string, error) {
	for _, kv := range env {
		name, ok := strings.CutPrefix(kv, "GOTOOLCHAIN=")
		if !ok {
			continue
		}
		if !slices.Contains(h.installed, name) {
			return "", errors.New("toolchain " + name + " is not installed")
		}
		return "go version " + name + " darwin/arm64", nil
	}
	return h.version, nil
}

func pinnedAtWaveStart(t *testing.T, host *movingHost) *core.ToolchainPin {
	t.Helper()
	pin, err := core.NewToolchainPin(context.Background(), host.read, t.TempDir())
	if err != nil {
		t.Fatalf("NewToolchainPin: %v", err)
	}
	return pin
}

func toolchainProbingWorktree(t *testing.T, probe string) string {
	t.Helper()
	return gateLogWorktree(t, "\t@echo \"value=$$GOTOOLCHAIN\" > "+probe+"\n")
}

func policyRoot(t *testing.T, gatesJSON string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(`{"gates":{`+gatesJSON+`}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func runPinned(ctx context.Context, worktree string, pin *core.ToolchainPin) map[string]ciparity.GateOutcome {
	tokens := &consoleTokens{cpus: func() int { return 14 }}
	return composedGatesPinned(io.Discard, newSelectionShadow(), func(io.Writer, selectionRun) {}, tokens, pin)(ctx, worktree)
}

func TestComposedGatePin_AChangedToolchainRefusesEveryGateAsENVAndRunsNone(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	host := &movingHost{version: wavestartToolchain}
	pin := pinnedAtWaveStart(t, host)
	host.version = movedHostToolchain
	probe := filepath.Join(t.TempDir(), "probe")

	results := runPinned(context.Background(), toolchainProbingWorktree(t, probe), pin)

	for _, gate := range ciparity.RequiredComposedGates {
		outcome := results[gate]
		if outcome.Status != "fail" || outcome.Cause != ciparity.CauseEnv {
			t.Errorf("gate %s = status %q cause %q, want fail with cause %q", gate, outcome.Status, outcome.Cause, ciparity.CauseEnv)
		}
		for _, want := range []string{wavestartToolchain, movedHostToolchain} {
			if !strings.Contains(outcome.Tail, want) {
				t.Errorf("gate %s tail %q does not name %q", gate, outcome.Tail, want)
			}
		}
	}
	if _, err := os.Stat(probe); err == nil {
		t.Error("the test gate ran although the toolchain changed")
	}
	if missing := ciparity.MissingComposedGates(ciparity.GateStatuses(results)); len(missing) != len(ciparity.RequiredComposedGates) {
		t.Errorf("missing gates = %v, want all of %v", missing, ciparity.RequiredComposedGates)
	}
}

func TestComposedGatePin_AnUnchangedToolchainRunsTheGatesWithoutGOTOOLCHAIN(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	host := &movingHost{version: wavestartToolchain}
	pin := pinnedAtWaveStart(t, host)
	probe := filepath.Join(t.TempDir(), "probe")

	results := runPinned(context.Background(), toolchainProbingWorktree(t, probe), pin)

	if missing := ciparity.MissingComposedGates(ciparity.GateStatuses(results)); len(missing) != 0 {
		t.Errorf("gates %v are not green on an unchanged toolchain", missing)
	}
	if got := readProbe(t, probe); got != "value=" {
		t.Errorf("test gate GOTOOLCHAIN = %q, want it unset when the pin policy is off", got)
	}
}

func TestComposedGatePin_TheGateLogHeaderNamesTheToolchainAfterTheGOMAXPROCSLine(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	host := &movingHost{version: wavestartToolchain}
	pin := pinnedAtWaveStart(t, host)
	root := t.TempDir()
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 61})

	results := runPinned(ctx, toolchainProbingWorktree(t, filepath.Join(t.TempDir(), "probe")), pin)

	raw, err := os.ReadFile(results["test"].LogPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "GOMAXPROCS=") || lines[1] != "toolchain="+wavestartToolchain {
		t.Errorf("gate log = %q, want GOMAXPROCS= first and toolchain=%s second", raw, wavestartToolchain)
	}
}

func TestComposedGatePin_TheShadowRecordNamesTheToolchainOfTheGates(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	host := &movingHost{version: wavestartToolchain}
	pin := pinnedAtWaveStart(t, host)
	plane := t.TempDir()
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: plane, Cycle: 62})

	runPinned(ctx, toolchainProbingWorktree(t, filepath.Join(t.TempDir(), "probe")), pin)

	recs := shadowRecords(t, plane)
	if len(recs) != 1 || recs[0].Toolchain != wavestartToolchain {
		t.Errorf("shadow records = %+v, want one record whose Toolchain is %q", recs, wavestartToolchain)
	}
}

func TestComposedGatePin_APinPolicyRunsTheGatesOnTheRecordedToolchainWhileTheHostMoved(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	host := &movingHost{version: wavestartToolchain, installed: []string{wavestartToolName}}
	pin := pinnedAtWaveStart(t, host)
	host.version = movedHostToolchain
	probe := filepath.Join(t.TempDir(), "probe")
	root := policyRoot(t, `"toolchain_pin":true`)
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 63})

	results := runPinned(ctx, toolchainProbingWorktree(t, probe), pin)

	if missing := ciparity.MissingComposedGates(ciparity.GateStatuses(results)); len(missing) != 0 {
		t.Fatalf("gates %v are not green with the pin on and the recorded toolchain installed", missing)
	}
	if got := readProbe(t, probe); got != "value="+wavestartToolName {
		t.Errorf("test gate GOTOOLCHAIN = %q, want value=%s", got, wavestartToolName)
	}
	raw, err := os.ReadFile(results["test"].LogPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "toolchain="+wavestartToolchain+"\n") {
		t.Errorf("gate log = %q, want the recorded toolchain the gate ran on", raw)
	}
}

func TestComposedGatePin_AMissingPinnedToolchainIsENVOnEveryGateAndNeverARed(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	host := &movingHost{version: wavestartToolchain}
	pin := pinnedAtWaveStart(t, host)
	host.version = movedHostToolchain
	probe := filepath.Join(t.TempDir(), "probe")
	root := policyRoot(t, `"toolchain_pin":true`)
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 64})

	results := runPinned(ctx, toolchainProbingWorktree(t, probe), pin)

	for _, gate := range ciparity.RequiredComposedGates {
		outcome := results[gate]
		if outcome.Status != "fail" || outcome.Cause != ciparity.CauseEnv || !strings.Contains(outcome.Tail, wavestartToolchain) {
			t.Errorf("gate %s = %+v, want fail with cause %q naming %q", gate, outcome, ciparity.CauseEnv, wavestartToolchain)
		}
		if len(outcome.Reds.Keys) != 0 {
			t.Errorf("gate %s carries reds %v for a missing toolchain", gate, outcome.Reds.Keys)
		}
	}
	if _, err := os.Stat(probe); err == nil {
		t.Error("the test gate ran although the pinned toolchain is missing")
	}
}

func TestComposedGatePin_TheProductionRunnerLogsTheGoItRuns(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	root := t.TempDir()
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 65})
	worktree := toolchainProbingWorktree(t, filepath.Join(t.TempDir(), "probe"))

	results := composedGatesTo(&bytes.Buffer{})(ctx, worktree)

	raw, err := os.ReadFile(results["test"].LogPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[1], "toolchain=go version go") {
		t.Errorf("production gate log = %q, want a second line toolchain=go version go…", raw)
	}
	recs := shadowRecords(t, root)
	if len(recs) != 1 || !strings.HasPrefix(recs[0].Toolchain, "go version go") {
		t.Errorf("production shadow records = %+v, want one record naming the go that ran the gates", recs)
	}
}

func TestComposedGatePin_ThePinPolicyOfTheSiteProjectReachesTheProductionRunner(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "")
	probe := filepath.Join(t.TempDir(), "probe")
	root := policyRoot(t, `"toolchain_pin":true`)
	ctx := core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: root, Cycle: 66})
	worktree := toolchainProbingWorktree(t, probe)
	hostLine, err := core.GoVersionReader(context.Background(), worktree, nil)
	if err != nil {
		t.Fatal(err)
	}

	composedGatesTo(&bytes.Buffer{})(ctx, worktree)

	want := "value=" + strings.Fields(hostLine)[2]
	if got := readProbe(t, probe); got != want {
		t.Errorf("production test gate GOTOOLCHAIN = %q, want %q from the pin policy of the site project", got, want)
	}
}

func TestToolchainDir_PrefersTheGoSubdirectoryAndFallsBackToTheWorktree(t *testing.T) {
	t.Parallel()
	withGo := t.TempDir()
	if err := os.Mkdir(filepath.Join(withGo, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := toolchainDir(withGo), filepath.Join(withGo, "go"); got != want {
		t.Errorf("toolchainDir with go/ = %q, want %q", got, want)
	}
	plain := t.TempDir()
	if got := toolchainDir(plain); got != plain {
		t.Errorf("toolchainDir without go/ = %q, want %q", got, plain)
	}
	fileGo := t.TempDir()
	if err := os.WriteFile(filepath.Join(fileGo, "go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := toolchainDir(fileGo); got != fileGo {
		t.Errorf("toolchainDir with go as a file = %q, want %q", got, fileGo)
	}
}
