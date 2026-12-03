//go:build acs

// Package cycle2744 holds the predicates of evidence fidelity: the archive of each raw source, the demotion in size order and the budget.
package cycle2744

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	modulePath   = "github.com/mickeyyaya/evolve-loop/go"
	bundlePkg    = modulePath + "/internal/incidentbundle"
	gcPkg        = modulePath + "/internal/gc"
	policyPkg    = modulePath + "/internal/policy"
	cmdPkg       = modulePath + "/cmd/evolve"
	bundleDoc    = "docs/architecture/packages/internal-incidentbundle.md"
	fullCoverage = 100.0
)

func TestC2744_001_EachDemotedEntryResolvesThroughGetToItsRawSource(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: bundlePkg, Pattern: "^(TestAdd_ArchivesTheRawSourceBeforeADemotion)$", Names: []string{"TestAdd_ArchivesTheRawSourceBeforeADemotion"}})
}

func TestC2744_002_TheBundleHoldsTheBudgetAndTheSmallFileStaysFull(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: bundlePkg, Pattern: "^(TestAdd_TheBundleNeverExceedsTheBudget|TestAdd_DemotesTheLargestFullEntryFirst)$", Names: []string{"TestAdd_TheBundleNeverExceedsTheBudget", "TestAdd_DemotesTheLargestFullEntryFirst"}})
}

func TestC2744_003_AFailedArchiveWriteChangesNothing(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: bundlePkg, Pattern: "^(TestAdd_AFailedArchiveWriteChangesNothing)$", Names: []string{"TestAdd_AFailedArchiveWriteChangesNothing"}})
}

func TestC2744_004_TheVerbPrintsOneLineForEachDemotion(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: cmdPkg, Pattern: "^(TestIssueEvidenceAdd_PrintsOneLineForEachDemotion)$", Names: []string{"TestIssueEvidenceAdd_PrintsOneLineForEachDemotion"}})
}

func TestC2744_005_GcNeverDeletesTheArchiveAndAWriteOverTheCapNamesThePolicyKey(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: gcPkg, Pattern: "^(TestApply_NeverDeletesTheEvidenceArchive|TestProtected_TheEvidenceArchiveAndItsObjects|TestPlan_NeverListsTheEvidenceArchive)$", Names: []string{"TestApply_NeverDeletesTheEvidenceArchive", "TestProtected_TheEvidenceArchiveAndItsObjects", "TestPlan_NeverListsTheEvidenceArchive"}})
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: bundlePkg, Pattern: "^(TestAdd_AWriteOverTheArchiveCapFailsTheAddAndNamesThePolicyKey)$", Names: []string{"TestAdd_AWriteOverTheArchiveCapFailsTheAddAndNamesThePolicyKey"}})
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: cmdPkg, Pattern: "^(TestIssueEvidenceAdd_AWriteOverTheArchiveCapExitsOneAndNamesThePolicyKey)$", Names: []string{"TestIssueEvidenceAdd_AWriteOverTheArchiveCapExitsOneAndNamesThePolicyKey"}})
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: policyPkg, Pattern: "^(TestIncidentEvidenceLimits_DefaultsAndOverrides)$", Names: []string{"TestIncidentEvidenceLimits_DefaultsAndOverrides"}})
}

func TestC2744_006_EachSourceIsArchivedAndEachDemotionPrintsAndTheFirstLineGivesTheState(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: bundlePkg, Pattern: "^(TestAdd_DemotesTheLargestExtractToAnArchivedPointer|TestAdd_ASourceAboveTheCapEntersAsAnExtract|TestAdd_AnExtractCopyLosesTheAccountNameAndPassesCheck|TestAdd_ReturnsTheHeldEntryForARepeatSourceWithoutADemotion)$", Names: []string{"TestAdd_DemotesTheLargestExtractToAnArchivedPointer", "TestAdd_ASourceAboveTheCapEntersAsAnExtract", "TestAdd_AnExtractCopyLosesTheAccountNameAndPassesCheck", "TestAdd_ReturnsTheHeldEntryForARepeatSourceWithoutADemotion"}})
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: cmdPkg, Pattern: "^(TestIssueEvidenceAdd_FirstLineGivesTheStateOfTheNewEntry)$", Names: []string{"TestIssueEvidenceAdd_FirstLineGivesTheStateOfTheNewEntry"}})
}

func TestC2744_007_EveryChangedFunctionIsFullyCoveredAndThePackageNotePassesSteLint(t *testing.T) {
	goDir := acsassert.GoModuleDir(t)
	covered := []struct {
		pkg, run string
		funcs    []string
	}{
		{"./internal/incidentbundle", "", nil},
		{"./internal/policy", "^TestIncidentEvidence", []string{"IncidentEvidenceSourceCapBytes", "IncidentEvidenceArchiveCapBytes"}},
		{"./internal/gc", "^(TestApply_NeverDeletes|TestApply_RefusesProtectedPaths|TestProtected_)", []string{"protected"}},
		{"./cmd/evolve", "^(TestIssueEvidenceAdd_|TestRunIssue_)", []string{"runIssueEvidenceAdd"}},
	}
	for _, c := range covered {
		profile := filepath.Join(t.TempDir(), "cover.out")
		args := []string{"test", "-count=1", "-coverprofile", profile}
		if c.run != "" {
			args = append(args, "-run", c.run)
		}
		out, errOut, code, err := acsassert.SubprocessOutputIn(goDir, "go", append(args, c.pkg)...)
		if err != nil || code != 0 {
			t.Fatalf("go test %s exited %d (err=%v)\n%s\n%s", c.pkg, code, err, acsassert.OutputTail(out, 30), acsassert.OutputTail(errOut, 30))
		}
		funcs, errOut, code, err := acsassert.SubprocessOutputIn(goDir, "go", "tool", "cover", "-func", profile)
		if err != nil || code != 0 {
			t.Fatalf("go tool cover %s exited %d (err=%v)\n%s", c.pkg, code, err, errOut)
		}
		names := c.funcs
		if names == nil {
			for _, line := range strings.Split(funcs, "\n") {
				if fields := strings.Fields(line); len(fields) >= 3 && fields[0] != "total:" {
					names = append(names, fields[1])
				}
			}
		}
		for _, name := range names {
			if pct, err := acsassert.FuncCoverage(funcs, name); err != nil || pct < fullCoverage {
				t.Errorf("%s: function %s is at %.1f%% (err=%v), want 100.0%%", c.pkg, name, pct, err)
			}
		}
	}

	root := acsassert.RepoRoot(t)
	bin := filepath.Join(t.TempDir(), "evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", filepath.Join(root, "go"), "build", "-o", bin, "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("go build ./cmd/evolve failed (exit=%d err=%v)\n%s\n%s", code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 40))
	}
	doc := filepath.Join(root, bundleDoc)
	stdout, stderr, code, err = acsassert.SubprocessOutput(bin, "docs", "ste-lint", "--strict", doc)
	if err != nil || code != 0 || !strings.Contains(stdout+stderr, "0 finding(s)") {
		t.Errorf("ste-lint --strict is not clean (exit=%d err=%v)\n%s\n%s", code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 40))
	}
	// acs-predicate: config-check
	for _, needle := range []string{"largest", "`extract`", "`pointer`", "`incident.evidence.source_cap_bytes`", "`incident.evidence.archive_cap_bytes`", "`evidence-archive`"} {
		if !acsassert.FileContains(t, doc, needle) {
			t.Errorf("%s must state the order of demotion: it lacks %s", bundleDoc, needle)
		}
	}
}

func TestC2744_008_APointerIsValidOnlyWhenTheArchiveKeepsItsSourceAndTheCliReachesTheArchive(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: bundlePkg, Pattern: "^(TestCheck_FlagsAPointerWhoseSourceIsNotArchived)$", Names: []string{"TestCheck_FlagsAPointerWhoseSourceIsNotArchived"}})
	acsassert.GoTests(t, acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: cmdPkg, Pattern: "^(TestIssueEvidenceAdd_ArchivesTheRawSourceThroughTheProductionCaller)$", Names: []string{"TestIssueEvidenceAdd_ArchivesTheRawSourceThroughTheProductionCaller"}})
}
