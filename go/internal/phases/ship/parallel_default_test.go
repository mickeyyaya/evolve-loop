package ship

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/paralleltest"
)

const (
	seamRepoContract         = "swaps the repoContractTestFn package variable through swapRepoContractTest"
	seamRepoContractPackages = "swaps the repoContractPackages package variable"
	seamGoTestJSON           = "swaps the goTestJSONFn package variable through swapGoTestJSON"
	seamMarshalJSON          = "swaps the marshalJSON package variable through stubMarshalJSON"
	seamExecutable           = "swaps the osExecutable package variable through stubRunningExecutable"
	seamMarshalIndent        = "swaps the marshalIndentJSON package variable"
	seamStdoutPipe           = "swaps the stdoutPipe package variable"
	seamInboxItem            = "swaps the readInboxItem and marshalInboxItem package variables"
	seamBackstopClock        = "swaps the importerBackstopTimeout package variable through swapImporterBackstopTimeout"

	seamBackstopGoTest = "swaps the importerBackstopTimeout and goTestJSONFn package variables through runBackstopWith"
)

var serialTests = map[string]string{
	"ship.TestPackSelectionDigest_FollowsThePackagePatterns":                         seamRepoContractPackages,
	"ship.TestPersonaLint_EachCheckErrorFailsTheLint":                                "swaps seam personaChecks",
	"ship.TestPhase_TheRepoContractPackRunsOutsideTheShipWindow":                     seamRepoContract,
	"ship.TestShipPhase_AStepRedOnMainParksNoLane":                                   seamRepoContract,
	"ship.TestAppendQuarantineManifestCoverfix_AnEncodingFailureLeavesNoManifest":    seamMarshalIndent,
	"ship.TestRepairSelfSHAPinCoverfix_AnUnlocatableExecutableDeclines":              seamExecutable,
	"ship.TestRepinPostCycleCoverfix_AnUnknownRunningBinaryLeavesThePinUntouched":    seamExecutable,
	"ship.TestAppendShipJournal_ReportsEveryWriteFailure":                            seamMarshalJSON,
	"ship.TestDiscardBinaryChurn_NeverRemovesRunningExecutable":                      seamExecutable,
	"ship.TestExplanationViewSHA_HashesTheSealedViewDeterministically":               seamMarshalJSON,
	"ship.TestItemConsumerStage_EveryFailureIsLoudAndLeavesTheItemPickable":          seamInboxItem,
	"ship.TestManualShipSuccess_LeavesUntrackedGoBinEvolvePresent":                   seamExecutable,
	"ship.TestRepoContractGate_DiscoveryFailureIsInfra":                              seamRepoContract,
	"ship.TestRepoContractGate_ADeadlineKillOnTheImporterBackstopIsACapacityFailure": seamBackstopClock,
	"ship.TestImporterBackstop_RealGoTestRun":                                        seamBackstopGoTest,
	"ship.TestImporterBackstop_AParentDeadlineKeepsTheGateCode":                      seamBackstopGoTest,
	"ship.TestRepoContractGate_EnforceGreenPasses":                                   seamRepoContract,
	"ship.TestRepoContractGate_EnforceRedFailsWithDedicatedCode":                     seamRepoContract,
	"ship.TestRepoContractGate_OffSkips":                                             seamRepoContract,
	"ship.TestRepoContractGate_PersistentAmbiguityIsInfraClassedExactlyTwoRuns":      seamRepoContract,
	"ship.TestRepoContractGate_RealTestFailureIsContractRedWithoutRetry":             seamRepoContract,
	"ship.TestRepoContractGate_RedErrorMessageNamesFailingTests":                     seamRepoContract,
	"ship.TestRepoContractGate_RedMessagesDistinguishFixedPackFromAddedTests":        seamRepoContract,
	"ship.TestRepoContractGate_ScanLogPersistedOnGreenAndRedRuns":                    seamRepoContract,
	"ship.TestRepoContractGate_TheLoopLogCarriesOneSummaryLinePerRun":                seamRepoContract,
	"ship.TestRepoContractGate_WithoutAScanLogTheNotesStayOnStderr":                  seamRepoContract,
	"ship.TestRepoContractGate_APassAfterAnInfraRetryIsNotAPlainGreen":               seamRepoContract,
	"ship.TestRepoContractGate_WithoutAScanLogAnInfraRetryStaysOnStderr":             seamRepoContract,
	"ship.TestRepoContractGate_ASecondRunKeepsTheScanLogOfTheFirst":                  seamRepoContract,
	"ship.TestRepoContractGate_AnUnopenableScanLogKeepsTheNotesOnStderr":             seamRepoContract,
	"ship.TestRepoContractGate_TransientFailureRetriesOnceThenShips":                 seamRepoContract,
	"ship.TestRepoContractGate_UnknownStageFailsTowardEnforce":                       seamRepoContract,
	"ship.TestRepoContractPack_ShipAndTheBuildFloorMakeOneDecision":                  seamRepoContract,
	"ship.TestRunGoTestJSON_AStdoutPipeFailureNeverStartsTheProcess":                 seamStdoutPipe,
	"ship.TestRunNative_RepoContractGateReceivesRunWorkspace":                        seamRepoContract,
	"ship.TestRunRepoContractPack_NamesRedsOnlyForTheGatesRealRed":                   seamRepoContract,
	"ship.TestRunRepoContractPack_RunsTheGatesOwnPackAndNamesItsReds":                seamRepoContract,
	"ship.TestShipGate_BaseRedWithGreenMainAsksForTheFleetRebase":                    seamRepoContract,
	"ship.TestShipGate_BaseRedWithRedMainParks":                                      seamRepoContract,
	"ship.TestShip_RefusesLandingWhileOriginMainCIRed":                               seamRepoContract,
	"ship.TestShip_ShadowLandsWhileOriginMainCIRedAndRecordsTheRefusal":              seamRepoContract,
	"ship.TestShip_LandingsResumeWhenAGreenMainClosesTheCIStop":                      seamRepoContract,
	"ship.TestShip_AdmitsTheLaneThatCarriesTheCIStopFixItemAtEnforce":                seamRepoContract,
	"ship.TestShip_AdmitsTheCIFixLaneThatTheTriageDecisionCommits":                   seamRepoContract,
	"ship.TestShip_KeepsTheCIFixItemPendingWhileTheCIStopHoldsAfterTheFixLaneLands":  seamRepoContract,
	"ship.TestShip_RefusesAnotherLaneWhileTheCIStopHoldsEvenWhenItHasAScope":         seamRepoContract,
	"ship.TestShip_ShadowRecordsNoRefusalForTheCIFixLane":                            seamRepoContract,
	"ship.TestShip_CarryingTheFixItemOfALaneKeyStopStillNeedsTheKeyProof":            seamRepoContract,
	"ship.TestShip_CarryingTheFixItemOfAMixedStopStillNeedsTheKeyProof":              seamRepoContract,
	"ship.TestShipStop_AFixLandsAndReleasesTheStop":                                  seamRepoContract,
	"ship.TestShipStop_ANonFixParksAtEnforceAndLandsAtShadow":                        seamRepoContract,
	"ship.TestShipStop_TheRepoContractGateRefusesBeforeTheStopCheck":                 seamRepoContract,
	"ship.TestReplay_20261109":                                                       seamRepoContract,
	"ship.TestRunRepoContractTestsAlone_EveryPackageGreenIsGreen":                    seamGoTestJSON,
	"ship.TestRunRepoContractTestsAlone_KeepsTheUnprovenAndTheStillRed":              seamGoTestJSON,
	"ship.TestRunRepoContractPack_AWorkflowOnlyChangeRunsTheTestsThatReadIt":         seamGoTestJSON,
	"ship.TestRunRepoContractFastPack_RunsThePatternsAndOnlyTheFastSelection":        seamGoTestJSON,
	"ship.TestRunRepoContractFastPack_ARedNamesTheTest":                              seamGoTestJSON,
	"ship.TestRunRepoContractPack_ADocsOnlyLaneGetsTheSameByNameCallAsAWorkflowLane": seamGoTestJSON,
	"ship.TestRepoContractGate_AnAddedTmuxTestRunsTheOrphanGuardByName":              seamGoTestJSON,
	"ship.TestRepoContractGate_ARedOrphanGuardBlocksShipAndNamesItself":              seamGoTestJSON,
	"ship.TestRunRepoContractGate_AWorkflowOnlyChangeRunsTheTestsThatReadIt":         seamGoTestJSON,
	"ship.TestRunRepoContractPack_AGoOnlyChangeLeavesOutTheDataSet":                  seamGoTestJSON,
	"ship.TestRunRepoContractGate_AGoOnlyChangeLogsAndRunsTheAlwaysSet":              seamGoTestJSON,
	"ship.TestRunRepoContractGate_ADiscoveryFailureRefusesBeforeThePackRuns":         seamGoTestJSON,
	"ship.TestLandLostLease_ALeaseLostBeforeTheLandStepDeliversNoRecord":             "TDD-authored integration test without t.Parallel()",
	"ship.TestLandLostLease_ALiveLeaseDeliversAndTheLandStepSparesItAtTheCap":        "TDD-authored integration test without t.Parallel()",
}

func TestEveryTopLevelTestIsParallelOrListedSerial(t *testing.T) {
	t.Parallel()
	sources, err := paralleltest.Sources(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range paralleltest.Violations(sources, paralleltest.Config{Serial: serialTests}) {
		t.Error(v)
	}
}

func TestSerialByDefaultGuard_CatchesARealSeamTestMadeParallel(t *testing.T) {
	t.Parallel()
	sources, err := paralleltest.Sources(".")
	if err != nil {
		t.Fatal(err)
	}
	const name = "TestRepoContractGate_OffSkips"
	marker := "func " + name + "(t *testing.T) {\n"
	for path, src := range sources {
		if strings.Contains(src, marker) {
			sources[path] = strings.Replace(src, marker, marker+"\tt.Parallel()\n", 1)
		}
	}
	joined := strings.Join(paralleltest.Violations(sources, paralleltest.Config{Serial: serialTests}), "\n")
	if !strings.Contains(joined, "ship."+name+": calls t.Parallel but is listed as serial") {
		t.Fatalf("a seam-swapping test given t.Parallel must be flagged as listed serial; got %s", joined)
	}
	unlisted := strings.Join(paralleltest.Violations(sources, paralleltest.Config{}), "\n")
	if !strings.Contains(unlisted, "via helper swapRepoContractTest") {
		t.Fatalf("without its serial entry the test must be flagged through swapRepoContractTest; got %s", unlisted)
	}
}
