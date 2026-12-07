//go:build acs

package cycle2834

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runNamedTests(t *testing.T, pkg, pattern string) string {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-run", pattern, pkg)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %s exit=%d err=%v\n%s%s", pkg, pattern, code, err, stdout, stderr)
	}
	if strings.Contains(stdout, "no tests to run") {
		t.Fatalf("go test %s -run %s matched no test", pkg, pattern)
	}
	return stdout
}

func TestC2834_001_ProtectedDropMapsToSkippedProtected(t *testing.T) {
	reason := "protected-surface: go/internal/guards/phase.go — control-plane changes go through the console route (operator-gated), not lane top_n"
	if got := cyclestate.SkippedOutcome([]string{reason}); got != "SKIPPED_PROTECTED" {
		t.Errorf("SkippedOutcome(protected drop) = %q, want SKIPPED_PROTECTED", got)
	}
	runNamedTests(t, "./internal/cyclestate", "TestSkippedOutcome|TestSkippedProtectedIsADistinctNamedOutcome")
	runNamedTests(t, "./internal/core", "TestRunCycle_TriageDropForProtectedSurfaceEndsSkippedProtected")
}

func TestC2834_002_UnexplainedSkipStaysSkippedUnknown(t *testing.T) {
	for name, reasons := range map[string][]string{
		"none":     nil,
		"other":    {"stale: already shipped"},
		"mixed":    {"protected-surface: go/x.go — y", "stale: already shipped"},
		"blank":    {" "},
		"untagged": {"the source surface is protected"},
	} {
		if got := cyclestate.SkippedOutcome(reasons); got != cyclestate.CycleOutcomeSkippedUnknown {
			t.Errorf("%s: SkippedOutcome(%q) = %q, want SKIPPED_UNKNOWN", name, reasons, got)
		}
	}
}

func TestC2834_003_WaveStatusLinePrintsTheNewOutcome(t *testing.T) {
	runNamedTests(t, "./cmd/evolve", "TestWaveCycleText_PrintsTheProtectedOutcomeName|TestProtectedOutcomeCountsAsNonShipping")
}

func TestC2834_004_ProtectedNoWorkKeepsThePlannedCloseout(t *testing.T) {
	runNamedTests(t, "./internal/core", "TestIsTriageNoWorkResult_CoversTheProtectedOutcome|TestShouldWarnSkippedUnknown_SilentForTheProtectedOutcome")
}
