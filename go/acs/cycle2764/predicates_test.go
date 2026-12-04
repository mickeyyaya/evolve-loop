//go:build acs

package cycle2764

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/stelint"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	kbPkg        = "./internal/incidentkb"
	citePkg      = "./internal/citecheck"
	cmdPkg       = "./cmd/evolve"
	packageNote  = "docs/architecture/packages/internal-incidentkb.md"
	fullCoverage = "coverage: 100.0% of statements"
)

func goTest(t *testing.T, pkg string, args ...string) string {
	t.Helper()
	argv := append([]string{"test", "-count=1"}, args...)
	argv = append(argv, pkg)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", argv...)
	if err != nil || code != 0 {
		t.Fatalf("RED: go %s exit %d: %v\n%s", strings.Join(argv, " "), code, err, acsassert.OutputTail(stdout+stderr, 25))
	}
	return stdout
}

func namedTestsPass(t *testing.T, pkg string, names ...string) {
	t.Helper()
	out := goTest(t, pkg, "-v", "-run", "^("+strings.Join(names, "|")+")$")
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not pass in %s\n%s", name, pkg, acsassert.OutputTail(out, 15))
		}
	}
}

func TestC2764_001_TheHostCacheRecordFailsWithItsFindings(t *testing.T) {
	namedTestsPass(t, kbPkg, "TestCheckV2_TheHostCacheRecordFailsWithItsFindings")
}

func TestC2764_002_ACitationToAnAbsentEntryFails(t *testing.T) {
	namedTestsPass(t, kbPkg, "TestCheckV2_ACitationToAnAbsentEntryFails")
}

func TestC2764_003_AnUnknownCommitTestOrItemFails(t *testing.T) {
	namedTestsPass(t, kbPkg,
		"TestCheckV2_AnUnknownCommitTestOrItemFails",
		"TestCheckV2_ARecordFlagsEachNameOnceNoMatterHowOftenItCitesIt")
}

func TestC2764_004_ALineOutsideTheFileFails(t *testing.T) {
	namedTestsPass(t, citePkg,
		"TestCiteCheck_ALineOutsideTheFileFails",
		"TestCiteCheck_AnAbsentPathFails",
		"TestCiteCheck_ABrokenRelativeLinkFails",
		"TestCiteCheck_ACleanDocumentHasNoFindings")
}

func TestC2764_005_ARecordBeforeTheCutoffKeepsTheRulesOfSchema1(t *testing.T) {
	namedTestsPass(t, kbPkg,
		"TestCheckWith_ARecordBeforeTheCitationCutoffKeepsTheRulesOfSchema1",
		"TestCheckWith_ARecordOnOrAfterTheCitationCutoffMustBeSchema2",
		"TestCheckWith_ASchema2RecordBeforeTheCutoffIsStillChecked",
		"TestCitationCutoff_IsADateAfterEveryRecordOnMain")
}

func TestC2764_006_TheVerbsReachTheChecksFromTheCLI(t *testing.T) {
	namedTestsPass(t, cmdPkg,
		"TestRunIssue_CheckV2PrintsOkForACleanRecordAndCallsNoRemote",
		"TestRunIssue_CheckV2RefusesWhatTheRepositoryCannotResolve",
		"TestRunIssue_CheckV2KeepsTheRulesOfSchema1BeforeTheCutoff",
		"TestRunDocs_CiteCheckExitsZeroOnACleanDocument",
		"TestRunDocs_CiteCheckExitsOneAndNamesTheCitationOutsideTheFile",
		"TestRunDocs_CiteCheckNamesABrokenLinkAndAnAbsentPath",
		"TestRunDocs_CiteCheckUsageAndIOExitCodes",
		"TestRunDocs_ListsCiteCheckBesideSteLint")
}

func TestC2764_007_TheTargetsOfSection91HoldForSchema2(t *testing.T) {
	namedTestsPass(t, kbPkg,
		"TestCheckV2_ATimelineTimeMustBeExactUTC",
		"TestCheckV2_AFixedRecordNeedsAnAction",
		"TestCheckV2_ARecordThatNamesATestNeedsAnIndexRow",
		"TestCheckV2_ARecordNeedsABundle",
		"TestCheckV2_ARowOrALogWithNoCitationFails",
		"TestCheckAllWith_CollectsTheProblemsOfSchema2AndKeepsTheLegacyList")
}

func TestC2764_008_TheIncidentPackageIsAtFullCoverage(t *testing.T) {
	if out := goTest(t, kbPkg, "-cover"); !strings.Contains(out, fullCoverage) {
		t.Errorf("RED: %s is not at 100%% statement coverage\n%s", kbPkg, acsassert.OutputTail(out, 10))
	}
}

func TestC2764_009_TheCiteCheckPackageIsAtFullCoverage(t *testing.T) {
	if out := goTest(t, citePkg, "-cover"); !strings.Contains(out, fullCoverage) {
		t.Errorf("RED: %s is not at 100%% statement coverage\n%s", citePkg, acsassert.OutputTail(out, 10))
	}
}

func TestC2764_010_ThePackageNoteDescribesSchema2AndPassesSteLint(t *testing.T) {
	root := acsassert.RepoRoot(t)
	note := filepath.Join(root, filepath.FromSlash(packageNote))
	// acs-predicate: config-check
	for _, want := range []string{"incident-record/2", "CitationCutoff"} {
		acsassert.FileContains(t, note, want)
	}
	words, err := stelint.LoadStandard(root)
	if err != nil {
		t.Fatal(err)
	}
	findings, err := stelint.LintFile(note, stelint.Options{Words: words})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if !f.IsSkipNotice() {
			t.Errorf("RED: ste-lint finding at %s:%d [%s] %s", packageNote, f.Line, f.Rule, f.Message)
		}
	}
}

func TestC2764_011_TheFourTestsOfTheI16RowAreGreenAndTheRealTreeStillPasses(t *testing.T) {
	namedTestsPass(t, kbPkg,
		"TestCheckV2_TheHostCacheRecordFailsWithItsFindings",
		"TestCheckV2_ACitationToAnAbsentEntryFails",
		"TestCheckV2_AnUnknownCommitTestOrItemFails",
		"TestRealTree_EveryRecordPassesTheCheck")
	namedTestsPass(t, citePkg, "TestCiteCheck_ALineOutsideTheFileFails")
}
