//go:build acs

package cycle2823

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	policyPackage   = "./internal/policy"
	gcpolicyPackage = "./internal/gcpolicy"
	gcPackage       = "./internal/gc"
	rootwirePackage = "./internal/events/rootwire"
	commandPackage  = "./cmd/evolve"
	protectFile     = "logprotect.go"
	pinFile         = "logpin.go"
	coverageRun     = "^(TestPlan_|TestProtect|TestPin|TestHold|TestLoad)"
)

func TestC2823_001_TheEventsConfigTestsPass(t *testing.T) {
	names := []string{
		"TestEventsConfig_CompiledDefaultsMatchTheChannelTable",
		"TestEventsConfig_AnUnknownKeyFails",
		"TestEventsConfig_ARouteMustParse",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: policyPackage,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2823_002_EachChannelHasOneLogCategory(t *testing.T) {
	names := []string{
		"TestLogCatalog_HasOneCategoryForEachChannel",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gcpolicyPackage,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2823_003_ProtectKeepsTheCursorSegmentsAndTheTailStaysPinned(t *testing.T) {
	names := []string{
		"TestPlan_ProtectKeepsTheCursorSegmentAndEveryLaterOne",
		"TestPlan_ProtectUsesTheOldestPELCursorOfAGroup",
		"TestPlan_NeverDeletesTheTailSegment",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gcPackage,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2823_004_ProtectRulesHoldForEveryCursorShape(t *testing.T) {
	names := []string{
		"TestPlan_ProtectTakesTheLowerOfTheGroupCursorAndTheOldestPELCursor",
		"TestPlan_ProtectTakesTheLowestCursorAcrossSubscriptions",
		"TestPlan_ProtectHoldsNothingForAPausedSubscription",
		"TestPlan_ProtectHoldsOnlyTheChannelThatTheCursorNames",
		"TestPlan_ProtectKeepsEverySegmentWhenTheCursorIsBelowTheOldestOne",
		"TestPlan_ProtectKeepsTheWholeChannelAndWarnsWhenACursorFileIsCorrupt",
		"TestPlan_ProtectKeepsTheWholeChannelAndWarnsWhenAPELFileIsCorrupt",
		"TestPlan_ProtectWithNoSubscriptionDirectoryAddsNoWarning",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gcPackage,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2823_005_RootwireReadsTheEventsConfig(t *testing.T) {
	names := []string{
		"TestAttach_ReadsTheEventsBlockOfPolicyJSON",
		"TestConfigOf_MapsTheSegmentMBOfAConfiguredChannelToSegmentBytes",
		"TestAttach_AFailedPolicyLoadPublishesTheDefaultsAndPrintsOneLine",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: rootwirePackage,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
	source := filepath.Join(acsassert.RepoRoot(t), "go", "internal", "events", "rootwire", "rootwire.go")
	if !acsassert.FileNotContains(t, source, "EventsDefaults(") {
		t.Errorf("rootwire.go still calls EventsDefaults()")
	}
}

func TestC2823_006_TheGCPlanOfTheEvolveCommandReachesProtect(t *testing.T) {
	names := []string{
		"TestPlanRunDirGC_KeepsTheSegmentsThatAnEventSubscriptionStillNeeds",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: commandPackage,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2823_007_TheProtectCodeIsFullyCovered(t *testing.T) {
	dir := filepath.Join(acsassert.RepoRoot(t), "go")
	profile := filepath.Join(t.TempDir(), "gc.cover")
	out, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-run", coverageRun, "-coverprofile="+profile, gcPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test with coverage: exit %d, %v\n%s", code, err, acsassert.OutputTail(out+errOut, 30))
	}
	funcs, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "tool", "cover", "-func="+profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover: exit %d, %v\n%s", code, err, errOut)
	}
	listed := map[string]int{}
	for _, line := range strings.Split(funcs, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		for _, file := range []string{protectFile, pinFile} {
			if !strings.Contains(fields[0], "/"+file+":") {
				continue
			}
			listed[file]++
			pct, perr := strconv.ParseFloat(strings.TrimSuffix(fields[len(fields)-1], "%"), 64)
			if perr != nil || pct < 100 {
				t.Errorf("%s coverage = %q, want 100.0%%", strings.Join(fields, " "), fields[len(fields)-1])
			}
		}
	}
	if listed[protectFile] == 0 {
		t.Errorf("%s lists no function of %s: the Protect code must live in that file", gcPackage, protectFile)
	}
	if listed[pinFile] == 0 {
		t.Errorf("%s lists no function of %s", gcPackage, pinFile)
	}
}
