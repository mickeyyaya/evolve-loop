//go:build acs

package cycle2709

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const cmdEvolvePackage = "./cmd/evolve"

var laneCmdTests = []string{
	"TestCLILintVerb_HelpFlagPrintsUsageAndFlagsAndExitsZero",
	"TestCLILintVerb_UnknownFlagAndStrayArgumentAreUsageErrors",
	"TestCLILintVerb_MissingReferenceExitsWithTheIOCode",
	"TestCLILintVerb_UnreadableBaselineExitsWithTheIOCode",
	"TestCLILintVerb_EmptyReferenceFailsWithNewFindings",
	"TestCLILintVerb_TrackedTreePassesAndJSONIsDecodable",
	"TestPrintCLILintReport_TextMarksBaselinedAndNewFindings",
	"TestRenderHelp_EachVerbSitsInOneKnownGroupWithAShortSummary",
	"TestRenderHelp_GroupsKeepTheirOrderAndAnEmptyGroupIsLeftOut",
	"TestRenderHelp_AVerbInNoKnownGroupStaysOutOfTheHelp",
	"TestCLILint_RunsThroughTheCLIGroupAndPassesOnTheTrackedTree",
	"TestCLILint_UsageAndIOFaultsExitWithTheirCodes",
	"TestCLILint_TextReportMarksNewAndBaselinedFindings",
	"TestCLIGroup_BareCLINamesBothVerbsAndExitsWithUsage",
}

func TestC2709_015_TheLaneCmdEvolveTestsPassWithoutTheWholePackageSweep(t *testing.T) {
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	run := "^(" + strings.Join(laneCmdTests, "|") + ")$"
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-v", "-run", run, cmdEvolvePackage)
	out := stdout + stderr
	if code != 0 {
		t.Fatalf("RED: go test -run <lane tests> %s exited %d\n%s", cmdEvolvePackage, code, acsassert.OutputTail(out, 20))
	}
	for _, name := range laneCmdTests {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("RED: %s did not run and pass in %s", name, cmdEvolvePackage)
		}
	}
	if strings.Contains(out, "--- FAIL:") {
		t.Errorf("RED: a lane test fails in %s\n%s", cmdEvolvePackage, acsassert.OutputTail(out, 20))
	}
}
