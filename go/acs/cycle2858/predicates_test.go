//go:build acs

package cycle2858

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	retroRecordID     = "2026-11-29-wave-194-retrospective"
	noTestsMarker     = "no tests to run"
	restartCheckPhase = "evolve issue restart-check"
	releasePhase      = "evolve loop-stop --release"
	noProofRecord     = "---\n" +
		"schema: incident-retro/1\n" +
		"id: " + retroRecordID + "\n" +
		"title: wave 194 stopped on a shared verify-lock fault\n" +
		"wave: 194\n" +
		"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
		"trigger: {kind: brake, step: A4, ev: src-01}\n" +
		"status: actions-filed\n" +
		"records: []\n" +
		"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\n" +
		"causes:\n" +
		"  - id: C1\n" +
		"    class: host-state-test\n" +
		"    claim: \"the build floor reads the host cache\"\n" +
		"    status: hypothesis\n" +
		"    deciding_step: \"plan review\"\n" +
		"    executing_step: \"build floor\"\n" +
		"    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n" +
		"actions:\n" +
		"  - {id: A1, cause: C1, tier: engineer, guard: TestVerifyLock, owner: lane, item: verify-lock, pr: 0, priority: P1, done: \"merged\", expires: \"\", paired_with: \"\", state: open}\n" +
		"restart: {containment: false, countermeasure: false, monitor: false}\n" +
		"effectiveness: {classes: [], unit: wave, checks: 3, results: []}\n" +
		"---\n\n# wave 194 stopped on a shared verify-lock fault\n"
)

func runNamedTests(t *testing.T, pattern string) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-run", pattern, "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("go test -run %s ./cmd/evolve exit=%d err=%v\n%s\n%s", pattern, code, err, stdout, stderr)
	}
	if strings.Contains(stdout+stderr, noTestsMarker) {
		t.Fatalf("pattern %s matched no test: the named test is absent\n%s", pattern, stdout)
	}
}

func buildEvolve(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "build", "-o", bin, "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("go build ./cmd/evolve exit=%d err=%v\n%s\n%s", code, err, stdout, stderr)
	}
	return bin
}

func recordRoot(t *testing.T, policyJSON string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "incidents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "incidents", retroRecordID+".md"), []byte(noProofRecord), 0o644); err != nil {
		t.Fatal(err)
	}
	if policyJSON != "" {
		if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policyJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestC2858_001_TheBoundaryRunsTheRestartCheckBeforeTheRelease(t *testing.T) {
	runNamedTests(t, `^(TestBoundaryLaunchSteps_TheRestartCheckRunsBeforeTheRelease|TestBoundaryLaunchSteps_ARefusedRestartCheckKeepsTheBrake|TestBoundaryLaunchSteps_TheIssueVerbHasAProductionHandler)$`)

	bin := buildEvolve(t)
	root := t.TempDir()
	goal := filepath.Join(root, "goal.txt")
	if err := os.WriteFile(goal, []byte("goal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, code, err := acsassert.SubprocessOutputIn(root, bin, "boundary", "run", "--dry-run", "--goal-text-file", goal, "--project-root", root)
	if err != nil || code != 0 {
		t.Fatalf("boundary run --dry-run exit=%d err=%v\n%s", code, err, stderr)
	}
	check := strings.Index(out, restartCheckPhase)
	release := strings.Index(out, releasePhase)
	if check < 0 || release < 0 || check > release {
		t.Fatalf("the dry run must list restart-check before the release (check at %d, release at %d):\n%s", check, release, out)
	}
}

func TestC2858_002_NoStoredProofRefusesTheRestart(t *testing.T) {
	runNamedTests(t, `^(TestRestartCheck_RefusesWithNoStoredProof|TestRestartCheck_RefusesAnUnmergedFixEvenWithAStoredProof)$`)

	bin := buildEvolve(t)
	root := recordRoot(t, `{"incident":{"restart":{"mode":"enforce"}}}`)
	out, stderr, code, _ := acsassert.SubprocessOutputIn(root, bin, "issue", "restart-check", "--project-root", root, "--record", retroRecordID)
	if code != 1 {
		t.Fatalf("an enforced gate on a record with no stored proof must exit 1, got %d\n%s\n%s", code, out, stderr)
	}
}

func TestC2858_003_ATriggerThatStillReadsBrakeRefusesTheRestart(t *testing.T) {
	runNamedTests(t, `^(TestRestartCheck_RefusesWhenTheTriggerStillReadsBrake|TestRestartCheck_ARefusedCheckinReadIsNotContainment|TestRestartCheck_RefusesWithNoRecurrenceMonitor)$`)
}

func TestC2858_004_ShadowModeLogsAndContinues(t *testing.T) {
	runNamedTests(t, `^TestRestartCheck_ShadowModeLogsAndContinues$`)

	bin := buildEvolve(t)
	root := recordRoot(t, `{"incident":{"restart":{"mode":"shadow"}}}`)
	out, stderr, code, _ := acsassert.SubprocessOutputIn(root, bin, "issue", "restart-check", "--project-root", root, "--record", retroRecordID)
	if code != 0 || !strings.Contains(out+stderr, "shadow") {
		t.Fatalf("a shadow gate must exit 0 and log its mode, got %d\n%s\n%s", code, out, stderr)
	}
}

func TestC2858_005_AnOverrideNeedsAReasonAndWritesARow(t *testing.T) {
	runNamedTests(t, `^TestRestartCheck_AnOverrideNeedsAReasonAndWritesARow$`)

	bin := buildEvolve(t)
	root := recordRoot(t, `{"incident":{"restart":{"mode":"enforce"}}}`)
	_, _, code, _ := acsassert.SubprocessOutputIn(root, bin, "issue", "restart-check", "--project-root", root, "--record", retroRecordID, "--override", "  ")
	if code != 10 {
		t.Fatalf("a blank override reason must be a usage error (exit 10), got %d", code)
	}
	timeline := filepath.Join(root, "knowledge-base", "incidents", retroRecordID, "timeline.ndjson")
	if _, err := os.Stat(timeline); err == nil {
		t.Fatalf("a refused override must write no timeline row, but %s exists", timeline)
	}
	_, stderr, code, _ := acsassert.SubprocessOutputIn(root, bin, "issue", "restart-check", "--project-root", root, "--record", retroRecordID, "--override", "the operator accepts this restart")
	if code != 0 {
		t.Fatalf("an override with a reason must let the enforced gate pass, got %d\n%s", code, stderr)
	}
	raw, err := os.ReadFile(timeline)
	if err != nil || !strings.Contains(string(raw), "restart-override") || !strings.Contains(string(raw), "the operator accepts this restart") {
		t.Fatalf("the override must write one timeline row with its reason: %v\n%s", err, raw)
	}
}

func TestC2858_006_TheRestartCheckExitsZeroWhenTheThreeConditionsHold(t *testing.T) {
	runNamedTests(t, `^(TestRestartCheck_PassesWhenContainmentCountermeasureAndMonitorHold|TestRestartCheck_WithoutARecordItChecksEachOpenBrakeRetrospective|TestRestartCheck_AnUnknownRecordIsAnError)$`)

	bin := buildEvolve(t)
	root := t.TempDir()
	_, stderr, code, _ := acsassert.SubprocessOutputIn(root, bin, "issue", "restart-check", "--project-root", root)
	if code != 0 {
		t.Fatalf("with no open brake retrospective the gate must exit 0, got %d\n%s", code, stderr)
	}
}

func TestC2858_007_TheModeIsReadFromPolicyDataNeverFromTheEnvironment(t *testing.T) {
	runNamedTests(t, `^(TestRestartCheck_TheModeComesFromPolicyNotTheEnvironment|TestRestartCheck_ShadowModeLogsAndContinues)$`)

	bin := buildEvolve(t)
	for name, tc := range map[string]struct {
		policy string
		code   int
	}{
		"no policy defaults to shadow": {"", 0},
		"policy enforce refuses":       {`{"incident":{"restart":{"mode":"enforce"}}}`, 1},
	} {
		root := recordRoot(t, tc.policy)
		out, stderr, code, _ := acsassert.SubprocessOutputIn(root, bin, "issue", "restart-check", "--project-root", root, "--record", retroRecordID)
		if code != tc.code {
			t.Errorf("%s: exit %d, want %d\n%s\n%s", name, code, tc.code, out, stderr)
		}
	}
}

func TestC2858_008_TheRestartGateServesPlanD31AsOneSuite(t *testing.T) {
	runNamedTests(t, `^(TestRestartCheck_|TestBoundaryLaunchSteps_)`)
}
