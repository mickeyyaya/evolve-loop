//go:build acs

package cycle2726

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const killingSocketReaperSource = `package main

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

func init() {
	gccmd.InjectedReapers = &gccmd.Reapers{
		Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{} },
		Sockets: func(context.Context) swarm.OrphanSocketReport {
			return swarm.OrphanSocketReport{Killed: []string{"host-socket"}}
		},
	}
}
`

func goTestInCmdEvolve(t *testing.T, runPattern string, overlay string) (string, int) {
	t.Helper()
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	args := []string{"test", "-count=1", "-run", runPattern}
	if overlay != "" {
		args = append(args, "-overlay="+overlay)
	}
	args = append(args, "./cmd/evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(goDir, "go", args...)
	if err != nil && code < 0 {
		t.Fatalf("go test could not run: %v", err)
	}
	return stdout + stderr, code
}

func killingSocketReaperOverlay(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	extra := filepath.Join(dir, "zz_killing_socket_reaper_test.go")
	if err := os.WriteFile(extra, []byte(killingSocketReaperSource), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(acsassert.RepoRoot(t), "go", "cmd", "evolve", "zz_killing_socket_reaper_test.go")
	body, err := json.Marshal(map[string]map[string]string{"Replace": {target: extra}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return overlay
}

func TestC2726_001_TheFleetLaneRefusalTestPassesWhileTheHostSocketReaperReportsAKill(t *testing.T) {
	out, code := goTestInCmdEvolve(t,
		"^TestRunCycleRun_AnEnforceFleetLaneWithNoPoolRefusesAtStartupWithTheWholeTextAndShipsNothing$",
		killingSocketReaperOverlay(t))
	if code != 0 {
		t.Errorf("RED: the refusal test failed under a host Sockets reaper that reports one kill (exit %d); it must inject no-op reapers\n%s", code, out)
	}
	if strings.Contains(out, "build failed") || strings.Contains(out, "[setup failed]") {
		t.Errorf("the run failed to build, not for the stderr reason\n%s", out)
	}
}

func TestC2726_002_EachExactStderrCycleRunTestInjectsTheNoopReapersThroughTheHelper(t *testing.T) {
	out, code := goTestInCmdEvolve(t, "^TestCycleRunReapers_", "")
	if code != 0 {
		t.Errorf("RED: the cmd/evolve structure scan failed (exit %d)\n%s", code, out)
	}
}

func TestC2726_003_GCOrphanSessionsIsUnchangedAndStillReportsKillsOnStderr(t *testing.T) {
	root := acsassert.RepoRoot(t)
	base := "HEAD"
	if mb, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "merge-base", "HEAD", "refs/remotes/origin/main"); code == 0 && strings.TrimSpace(mb) != "" {
		base = strings.TrimSpace(mb)
	}
	diff, stderr, code, err := acsassert.SubprocessOutput("git", "-C", root, "diff", base, "--", "go/cmd/evolve/cmd_loop_control.go")
	if code != 0 {
		t.Fatalf("git diff failed: exit %d: %v %s", code, err, stderr)
	}
	if strings.TrimSpace(diff) != "" {
		t.Errorf("go/cmd/evolve/cmd_loop_control.go changed against %s, but gcOrphanSessions takes no production change:\n%s", base, diff)
	}
	out, testCode := goTestInCmdEvolve(t, "^TestGCOrphanSessions_ReportsKilledSessionsAndSockets$", "")
	if testCode != 0 {
		t.Errorf("gcOrphanSessions no longer reports killed sessions and sockets (exit %d)\n%s", testCode, out)
	}
}
