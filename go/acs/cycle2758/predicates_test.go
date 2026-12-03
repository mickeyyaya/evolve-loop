//go:build acs

package cycle2758

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const gccmdPkg = "./internal/cli/gccmd"

func runNamed(t *testing.T, pattern string, mustPass ...string) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-count=1", "-run", pattern, "-v", gccmdPkg)
	out := stdout + stderr
	if err != nil && code < 0 {
		t.Fatalf("go test %s: %v", gccmdPkg, err)
	}
	if strings.Contains(out, "no tests to run") {
		t.Fatalf("pattern %s matched no test in %s:\n%s", pattern, gccmdPkg, out)
	}
	if code != 0 {
		t.Errorf("go test -run %s exit=%d:\n%s", pattern, code, out)
	}
	for _, name := range mustPass {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not pass:\n%s", name, out)
		}
	}
}

func TestC2758_001_AFakeLsofThatNeverReturnsStillLetsTheTrimRemoveTheAgedEntryAndSpareTheFreshOne(t *testing.T) {
	runNamed(t, "^(TestGCGoCache_AFakeLsofThatNeverReturnsStillTrimsTheAgedEntryAndSparesTheFreshOne|TestGCGoCache_TrimsExecutableDirsWithRemoveAllAndNeverStartsLsof)$",
		"TestGCGoCache_AFakeLsofThatNeverReturnsStillTrimsTheAgedEntryAndSparesTheFreshOne",
		"TestGCGoCache_TrimsExecutableDirsWithRemoveAllAndNeverStartsLsof")
}

func TestC2758_002_OverTheCapTheTrimRemovesLeastRecentlyUsedFirstAndNeverAnEntryUsedInTheLastHour(t *testing.T) {
	runNamed(t, "^(TestGCGoCache_OverTheCapTheLeastRecentlyUsedGoFirstAndNothingUsedInTheLastHourGoes|TestRunGC_TrimsTheGoBuildCacheToItsCapLeastRecentlyUsedFirst)$",
		"TestGCGoCache_OverTheCapTheLeastRecentlyUsedGoFirstAndNothingUsedInTheLastHourGoes",
		"TestRunGC_TrimsTheGoBuildCacheToItsCapLeastRecentlyUsedFirst")
}

func TestC2758_003_EachTrimOnEachPathEmitsOneSignalWithTheBytesRemovedAndTheReason(t *testing.T) {
	runNamed(t, "^(TestGCGoCache_ATrimSignalsTheBytesItRemovedWithTheReasonTtl|TestGCGoCache_ATrimToTheCapSignalsTheBytesItRemovedWithTheReasonCap|TestGCGoCache_ATrimByBothRulesSignalsOnceForEachReason|TestGCGoCache_ARunThatRemovesNothingOrOnlyPreviewsEmitsNoTrimSignal|TestGCGoCache_TheWaveEndGCSignalsItsTrim|TestMidWave_ItsCacheTrimSignalsTheBytesAndTheReason|TestGCGoCacheTrimmedCode_IsRegisteredForTheHostModule)$",
		"TestGCGoCache_ATrimSignalsTheBytesItRemovedWithTheReasonTtl",
		"TestGCGoCache_ATrimToTheCapSignalsTheBytesItRemovedWithTheReasonCap",
		"TestGCGoCache_ATrimByBothRulesSignalsOnceForEachReason",
		"TestGCGoCache_ARunThatRemovesNothingOrOnlyPreviewsEmitsNoTrimSignal",
		"TestGCGoCache_TheWaveEndGCSignalsItsTrim",
		"TestMidWave_ItsCacheTrimSignalsTheBytesAndTheReason",
		"TestGCGoCacheTrimmedCode_IsRegisteredForTheHostModule")
}

func TestC2758_004_TheIncidentRecordOf20261201CitesTheDryRunOutputAndTheDfNumbers(t *testing.T) {
	// acs-predicate: config-check
	root := acsassert.RepoRoot(t)
	rel := "docs/incidents/2026-12-01-the-go-build-cache-trim-spared-every-entry.md"
	record := filepath.Join(root, rel)
	if !acsassert.FileExists(t, record) {
		t.Fatalf("RED: %s missing on disk", rel)
	}
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--error-unmatch", rel); code != 0 {
		t.Errorf("RED: %s untracked, so it never ships", rel)
	}
	acsassert.FileContains(t, record, "evolve gc --only cache --dry-run")
	acsassert.FileContains(t, record, "liveness unknown: list open paths: context deadline exceeded")
	for _, df := range []string{"136 GiB", "44 GiB to 20 GiB", "20 GiB to 87 GiB", "67 GiB reclaimed"} {
		if !acsassert.FileContains(t, record, df) {
			t.Errorf("the record does not cite the df number %q", df)
		}
	}
}
