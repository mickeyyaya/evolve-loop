//go:build acs

package cycle2772

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	gcPkg    = "./internal/gc"
	gccmdPkg = "./internal/cli/gccmd"
	mainPkg  = "./cmd/evolve"
)

func TestC2772_001_TheCacheRowsCompareAllocatedBytesWithWhatTheTrimCountsThroughTheRealVerb(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestX13Review_TheCacheCounterRowFailsWhenAllocatedBytesOutrunWhatTheTrimCounts|TestX13Review_ManyFilesUnderOneBlockPassTheCacheRowsAndStayOnDisk|TestX13Review_TheCounterToleranceComesFromThePolicy)$",
		Names: []string{
			"TestX13Review_TheCacheCounterRowFailsWhenAllocatedBytesOutrunWhatTheTrimCounts",
			"TestX13Review_ManyFilesUnderOneBlockPassTheCacheRowsAndStayOnDisk",
			"TestX13Review_TheCounterToleranceComesFromThePolicy",
		},
	})
}

func TestC2772_002_FreeDiskUnderTheWarnLevelFailsTheDiskRowsAndNoFailRowHasActionNone(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestX13Review_FreeDiskUnderTheWarnLevelFailsTheDiskRowsAndEachFailNamesAnAction|TestX13Review_FreeDiskOverTheWarnLevelPassesTheDiskRows)$",
		Names: []string{
			"TestX13Review_FreeDiskUnderTheWarnLevelFailsTheDiskRowsAndEachFailNamesAnAction",
			"TestX13Review_FreeDiskOverTheWarnLevelPassesTheDiskRows",
		},
	})
}

func TestC2772_003_AFailRowRunsItsApplyOnceMoreAndTheRecordHoldsBothReadings(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestX13Review_AFailRowRunsItsApplyOnceMoreAndTheRecordHoldsBothReadings)$",
		Names: []string{
			"TestX13Review_AFailRowRunsItsApplyOnceMoreAndTheRecordHoldsBothReadings",
		},
	})
}

func TestC2772_004_TheRunWritesTheWaveRecordAndOneSignalAndTheBoundaryChainRunsTheStepOnceAfterGCBeforeTheLaunch(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestX13Review_TheRunWritesTheWaveRecordAndExactlyOneSignal|TestX13Review_ACleanProjectPassesEveryRowAndEmitsOneGCReviewPassSignal|TestX13Review_TheVerbPrintsEachRowAndTheJsonFlagPrintsTheRecord)$",
		Names: []string{
			"TestX13Review_TheRunWritesTheWaveRecordAndExactlyOneSignal",
			"TestX13Review_ACleanProjectPassesEveryRowAndEmitsOneGCReviewPassSignal",
			"TestX13Review_TheVerbPrintsEachRowAndTheJsonFlagPrintsTheRecord",
		},
	})
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: mainPkg,
		Pattern: "^(TestX13Review_TheBoundaryChainRunsTheReviewOnceAfterGCAndBeforeTheLaunch)$",
		Names: []string{
			"TestX13Review_TheBoundaryChainRunsTheReviewOnceAfterGCAndBeforeTheLaunch",
		},
	})
}

func TestC2772_005_AFailVerdictAndAnUnreadableDiskBothReachTheLaunchWithExitZero(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestX13Review_AFailVerdictExitsZeroAndACheckWithoutRetryRoutesToTheConsole|TestX13Review_AnUnreadableDiskStillExitsZeroAndRecordsAFailRow)$",
		Names: []string{
			"TestX13Review_AFailVerdictExitsZeroAndACheckWithoutRetryRoutesToTheConsole",
			"TestX13Review_AnUnreadableDiskStillExitsZeroAndRecordsAFailRow",
		},
	})
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: mainPkg,
		Pattern: "^(TestX13Review_AFailingReviewStepNeverStopsTheChainBeforeTheLaunch)$",
		Names: []string{
			"TestX13Review_AFailingReviewStepNeverStopsTheChainBeforeTheLaunch",
		},
	})
}

func TestC2772_006_AShadowCheckGetsShadowACheckWithoutRetryGetsConsoleRouteAndTheWaveIsTheOneThatEnds(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestX13Review_AShadowStageCheckWithPlannedItemsGetsShadowAndAnEnforcedOneFails|TestX13Review_AFailVerdictExitsZeroAndACheckWithoutRetryRoutesToTheConsole|TestX13Review_TheWaveNumberIsTheLastRecordedWaveAndTheFlagOverridesIt)$",
		Names: []string{
			"TestX13Review_AShadowStageCheckWithPlannedItemsGetsShadowAndAnEnforcedOneFails",
			"TestX13Review_AFailVerdictExitsZeroAndACheckWithoutRetryRoutesToTheConsole",
			"TestX13Review_TheWaveNumberIsTheLastRecordedWaveAndTheFlagOverridesIt",
		},
	})
}

func TestC2772_007_ARegisteredCheckWithNoReviewRowFailsTheGuard(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gcPkg,
		Pattern: "^(TestX13Review_EveryRegisteredCheckHasAReviewRow|TestX13Review_ACheckWithNoReviewRowIsNamedByTheGuard)$",
		Names: []string{
			"TestX13Review_EveryRegisteredCheckHasAReviewRow",
			"TestX13Review_ACheckWithNoReviewRowIsNamedByTheGuard",
		},
	})
}

func TestC2772_008_TheRealVerbRunsEndToEndAndEveryNewFunctionIsFullyCovered(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: mainPkg,
		Pattern: "^(TestX13Review_TheGCVerbOfTheBinaryRecordsTheReviewAndExitsZero)$",
		Names: []string{
			"TestX13Review_TheGCVerbOfTheBinaryRecordsTheReviewAndExitsZero",
		},
	})
	requireFullCoverage(t, gcPkg, regexp.MustCompile(`/internal/gc/review[^/]*\.go:`))
	requireFullCoverage(t, gccmdPkg, regexp.MustCompile(`/internal/cli/gccmd/cmd_gc_review[^/]*\.go:`))
}

func requireFullCoverage(t *testing.T, pkg string, file *regexp.Regexp) {
	t.Helper()
	dir := acsassert.GoModuleDir(t)
	profile := filepath.Join(t.TempDir(), "cover.out")
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-run", "^TestX13Review_", "-coverprofile", profile, pkg)
	if err != nil || code != 0 {
		t.Fatalf("go test -cover %s exit=%d err=%v\n%s", pkg, code, err, acsassert.OutputTail(stdout+stderr, 40))
	}
	if _, statErr := os.Stat(profile); statErr != nil {
		t.Fatalf("go test wrote no cover profile for %s: %v", pkg, statErr)
	}
	funcs, _, code, err := acsassert.SubprocessOutputIn(dir, "go", "tool", "cover", "-func", profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover -func exit=%d err=%v", code, err)
	}
	seen := 0
	for _, line := range strings.Split(funcs, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !file.MatchString(fields[0]) {
			continue
		}
		seen++
		pct, perr := strconv.ParseFloat(strings.TrimSuffix(fields[len(fields)-1], "%"), 64)
		if perr != nil || pct < 100 {
			t.Errorf("%s is covered %s by the TestX13Review_ tests, want 100.0%%", line, fields[len(fields)-1])
		}
	}
	if seen == 0 {
		t.Errorf("the cover profile of %s holds no function of %s: the review code is absent", pkg, file)
	}
}
