//go:build acs

package cycle2796

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/stelint"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	kbPackage     = "./internal/incidentkb"
	policyPackage = "./internal/policy"
	cliPackage    = "./cmd/evolve"
	packageDoc    = "docs/architecture/packages/internal-incidentkb.md"
)

func runNamed(t *testing.T, pkg string, names ...string) {
	t.Helper()
	dir := filepath.Join(acsassert.RepoRoot(t), "go")
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-v", "-run", pattern, pkg)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %s: exit %d, %v\n%s", pkg, pattern, code, err, acsassert.OutputTail(out+errOut, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s\n%s", name, pkg, acsassert.OutputTail(out, 20))
		}
	}
}

func TestC2796_001_EveryEventOfTheWindowIsInTheScopeLedger(t *testing.T) {
	runNamed(t, kbPackage, "TestRetro_EveryEventOfTheWindowIsInTheScopeLedger", "TestRetro_AnEventWithoutRunOutputHasOneEntryNamedByItsID")
}

func TestC2796_002_AnUnmappedEventFailsTheCheck(t *testing.T) {
	runNamed(t, kbPackage, "TestRetro_AnUnmappedEventFailsTheCheck", "TestRetro_AnExclusionNeedsAReasonFromTheFixedList")
}

func TestC2796_003_ASecondRunAppendsAndNeverRewrites(t *testing.T) {
	runNamed(t, kbPackage, "TestRetro_ASecondRunAppendsAndNeverRewrites", "TestRetro_ARewrittenRowBreaksTheChain")
}

func TestC2796_004_AnUnreadableSourceIsAnEventNotASkip(t *testing.T) {
	runNamed(t, kbPackage, "TestRetro_AnUnreadableSourceIsAnEventNotASkip")
}

func TestC2796_005_StdoutStderrAndExitCodeAreSeparateEntries(t *testing.T) {
	runNamed(t, kbPackage, "TestRetro_StdoutStderrAndExitCodeAreSeparateEntries")
}

func TestC2796_006_EachTriggerLogsItsInputs(t *testing.T) {
	runNamed(t, kbPackage, "TestRetroDue_EachTriggerLogsItsInputs", "TestRetroDue_AZeroCycleWaveNeverFiresTheShareTrigger")
}

func TestC2796_007_ARecordMovesBetweenStatesOnlyThroughTheCheckOfItsRow(t *testing.T) {
	runNamed(t, kbPackage,
		"TestRetroState_EachCheckMovesTheRecordOneStateAndOnlyThatCheck",
		"TestRetroState_AFailedCheckLeavesTheStateAndDoesNotSkipAhead",
		"TestRetroState_ANewEventAfterAnalyzedMovesTheRecordBackToScopedWithAnAmendmentRow")
}

func TestC2796_008_TheVerbPrintsTheScopeCountsThroughTheProductionCaller(t *testing.T) {
	runNamed(t, cliPackage,
		"TestRunIssue_RetroPrintsTheScopeCountsAndExitsZeroWhenEveryEventIsMapped",
		"TestRunIssue_RetroJSONCarriesTheSummaryLineAndTheCounts",
		"TestRunIssue_RetroExitsOneAndNamesTheCountWhenAnEventIsUnmapped",
		"TestRunIssue_RetroAnUnreadableSignalStoreIsAnUnmappedEvent",
		"TestRunIssue_RetroASecondRunAppendsToTheLedgerOfTheFirst",
		"TestRunIssue_RetroDueLogsTheInputsOfEachTriggerAndNeedsNoWindow",
		"TestRunIssue_RetroUsageErrorsExitTen")
}

func TestC2796_009_ChangedFunctionsAreFullyCoveredAndTheDocPassesSteLint(t *testing.T) {
	root := acsassert.RepoRoot(t)
	dir := filepath.Join(root, "go")
	profile := filepath.Join(t.TempDir(), "kb.cover")
	out, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-coverprofile="+profile, kbPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test with coverage: exit %d, %v\n%s", code, err, acsassert.OutputTail(out+errOut, 30))
	}
	funcs, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "tool", "cover", "-func="+profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover: exit %d, %v\n%s", code, err, errOut)
	}
	for _, fn := range []string{"CollectRetro", "ReadRetroScope", "CheckRetro", "VerifyRetroChain", "NextRetroState", "AppendRetroAmendment", "RetroDue", "ParseRetro", "CheckRetroBytes", "Summary"} {
		pct, err := acsassert.FuncCoverage(funcs, fn)
		if err != nil || pct < 100 {
			t.Errorf("%s coverage = %.1f%%, %v, want 100%%", fn, pct, err)
		}
	}

	if !acsassert.FileContains(t, filepath.Join(root, packageDoc), "incident-retro/1") {
		t.Errorf("%s does not describe incident-retro/1", packageDoc)
	}
	words, err := stelint.LoadStandard(root)
	if err != nil {
		t.Fatal(err)
	}
	findings, err := stelint.LintFile(filepath.Join(root, packageDoc), stelint.Options{Words: words})
	if err != nil || len(findings) != 0 {
		t.Errorf("ste-lint of %s = %d findings, %v: %+v", packageDoc, len(findings), err, findings)
	}
}

func TestC2796_010_TheRecordTypeTheTriggersAndThePolicyKeysServeD26ToD30(t *testing.T) {
	runNamed(t, kbPackage, "TestRetro_TheRecordTypeParsesAndTheSameCheckReadsIt", "TestRetro_CheckAllReadsARetrospectiveInTheIncidentDirectory")
	runNamed(t, policyPackage,
		"TestIncidentRetro_FirstValuesOfTheFourPlannedKeys",
		"TestIncidentRetro_OverridesAndNonPositiveValuesFallBackToTheDefaults",
		"TestIncidentRetro_AnIncidentBlockWithoutARetroBlockKeepsTheEvidenceKeys")
}

func TestC2796_011_TheVerbMapsAnEventToAnExclusionOrASessionLogSoARealWindowReachesUnmappedZero(t *testing.T) {
	runNamed(t, cliPackage,
		"TestRunIssue_RetroExcludeMapsACodeToAnExclusionWithAReasonFromTheFixedList",
		"TestRunIssue_RetroExcludeIsRepeatableAndMapsOnlyTheCodesItNames",
		"TestRunIssue_RetroAnExcludeReasonOutsideTheFixedListIsAUsageErrorAndWritesNoLedger",
		"TestRunIssue_RetroASessionLogRowThatNamesTheCodeMapsTheEventToThatLog",
		"TestRunIssue_RetroASessionLogThatDoesNotNameTheCodeLeavesTheEventUnmapped",
		"TestRunIssue_RetroARecordBeatsTheSessionLogAndTheSessionLogBeatsAnExclusion",
		"TestRunIssue_RetroASecondRunWithAnExclusionBringsAnUnmappedWindowToZeroAndOnlyAppends",
		"TestRunIssue_RetroWaveWindowReachesUnmappedZeroOnRealisticCodesThroughRecordSessionLogExclusionIncidentAndBrake")
}

func TestC2796_012_TheVerbReadsTheSelfHealIncidentsAndTheBrakeOfTheWindowAsEvents(t *testing.T) {
	runNamed(t, cliPackage,
		"TestRunIssue_RetroASelfHealIncidentOpenedInTheWindowIsAnEventMappedByItsRecordDoc",
		"TestRunIssue_RetroASelfHealIncidentWithNoRecordDocIsUnmappedUntilAnExclusionNamesItsFingerprint",
		"TestRunIssue_RetroAnUnreadableSelfHealStoreIsAnUnmappedEvent",
		"TestRunIssue_RetroABrakeEngagedInTheWindowIsAnEventAndABrakeOutsideItIsNot",
		"TestRunIssue_RetroABrakeFileThatCannotBeReadAsATimeIsAnUnmappedEventNotASkip")
}
