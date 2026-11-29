//go:build acs

package cycle2695

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func TestC2695_001_ARunDirOfAContinuationBoundCycleStaysPastDeleteAfterDaysAndArchiveAfterDays(t *testing.T) {
	specs := []acsassert.GoTestSpec{
		{Dir: acsassert.GoModuleDir(t), Package: "./internal/gc", Names: []string{
			"TestRunDirsCheck_ARunDirOfAContinuationBoundCycleStaysPastTheLadder",
			"TestRunDirsCheck_ABoundCycleIsFoundByTheBranchLeafWhenTheRegistryCycleIsZero",
		}},
		{Dir: acsassert.GoModuleDir(t), Package: "./cmd/evolve", Names: []string{
			"TestX1b_RunGCKeepsTheRunDirOfAContinuationBoundCycleOnBothBranches",
		}},
	}
	for _, spec := range specs {
		spec.Pattern = "^(" + strings.Join(spec.Names, "|") + ")$"
		acsassert.GoTests(t, spec)
	}
}

func TestC2695_002_AnArchivedRunOlderThanTheRetentionGoesAndTheRestOfArchiveStays(t *testing.T) {
	names := []string{
		"TestRunDirsCheck_AnArchivedRunOlderThanTheRetentionGoes",
		"TestRunDirsCheck_TheArchiveRetentionHasANinetyDayDefault",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/gc",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2695_003_TheReportListsEachRunDirWithItsRuleThroughGCCheck(t *testing.T) {
	specs := []acsassert.GoTestSpec{
		{Dir: acsassert.GoModuleDir(t), Package: "./internal/gc", Names: []string{
			"TestRunDirsCheck_TheReportListsEachRunDirWithItsRule",
			"TestRunDirsCheck_AnEvolveDirWithoutRunsScansToNothing",
		}},
		{Dir: acsassert.GoModuleDir(t), Package: "./cmd/evolve", Names: []string{
			"TestX1b_GCCheckOnlyRunDirsListsEachRunDirWithItsRule",
			"TestX1b_GCCheckNamesTheRunDirCheckAmongTheValidOnes",
		}},
	}
	for _, spec := range specs {
		spec.Pattern = "^(" + strings.Join(spec.Names, "|") + ")$"
		acsassert.GoTests(t, spec)
	}
}

func TestC2695_004_TheRunDirCheckIsRegisteredAfterTheThreeExistingChecks(t *testing.T) {
	names := []string{
		"TestDefaultChecks_WorktreesScanAndApply",
		"TestX11_SelectChecksAndBranchCheckScanApply",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/gc",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}
