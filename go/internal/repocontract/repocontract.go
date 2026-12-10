// Package repocontract owns ship's repo-contract fixed scanner pack: its suite
// list and whether it runs for a tree, shared by ship's gate and the build floor.
package repocontract

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

type thisPackage struct{}

func evolveLoopModule() string {
	module, _, _ := strings.Cut(reflect.TypeOf(thisPackage{}).PkgPath(), "/internal/")
	return module
}

func Packages() []string {
	return []string{
		"./internal/phasespec/...",
		"./internal/profiles/...",
		"./internal/phasecoherence/...",
		"./internal/routingtest/...",
		"./internal/rawgitratchet/...",
		"./internal/sizeratchet/...",
		"./internal/testmainexit/...",
		"./internal/repocontract/...",
		"./internal/policy/...",
		"./internal/guards/...",
		"./internal/acssuite/...",
		"./internal/fleet/...",
		"./internal/evalqualitycheck/...",
		"./internal/inboxrank/...",
		"./internal/ipcenv/...",
		"./internal/emptytests/...",
	}
}

type TestSelection struct {
	Package string
	Tests   []string
}

func TreeReadingTests() []TestSelection {
	selections := make([]TestSelection, 0, len(treeReadingSelections))
	for _, selection := range treeReadingSelections {
		selections = append(selections, TestSelection{Package: selection.Package, Tests: slices.Clone(selection.Tests)})
	}
	return selections
}

var treeReadingSelections = []TestSelection{
	{Package: "./cmd/evolve", Tests: []string{
		"TestAmpCycleRetireRejectsBadInputWithoutChangingState",
		"TestApicoverSubcommand_ByteParityWithStandalone",
		"TestBootCLIUpdate_ASmokeFailureWhileTheFamilyIsDrainedWarnsAndDoesNotHalt",
		"TestBootCLIUpdate_ASmokeFailureWithHealthyUsageStillHaltsTheLoop",
		"TestBootCLIUpdate_ASmokeFailureWithOnlyArgonDrainedStillHaltsAndNamesTheWindow",
		"TestBridgeEngineRootsAreEnumerated",
		"TestBridgeEngineRoots_EachWiresATokenResolver",
		"TestCLIContract_AlwaysVerbsWriteNothing",
		"TestCLIContract_AnAbsentRootIsNeverASilentSuccess",
		"TestCLIContract_EachCoreVerbPrintsOneEnvelope",
		"TestCLIContract_EachDebugCallIsSilentAndHasARoot",
		"TestCLIUpdateWiring_ABootTimeoutWithADrainedWindowIsAVerifiedQuotaCauseAndBenchesUntilTheReset",
		"TestCLIUpdateWiring_ABootTimeoutWithHealthyUsageStaysABootTimeout",
		"TestCLIUpdateWiring_ASmokeFailureWhileTheFamilyIsDrainedIsAVerifiedQuotaCause",
		"TestCLIUpdateWiring_ASmokeFailureWithHealthyUsageStaysASmokeFailure",
		"TestCLIUpdateWiring_ASmokeFailureWithOnlyArgonDrainedStaysASmokeFailureNamingTheWindow",
		"TestCenterlessConfigLoadSitesArePinned",
		"TestChainEngines_OneConstructionSite",
		"TestChainResultAndLoopResult_BoundaryRefreshJSONTagPresent",
		"TestChainResult_IsTheLeafResultWithNoReSpelledSchema",
		"TestClihealthUsage_PrintsEachCLIsTypedWindowsAndWritesNothing",
		"TestClihealthUsage_TheTableNamesEveryWindowAndAFailedProbeExitsOne",
		"TestCmd_ConvergenceDecide_AContinueNamesItsChanges",
		"TestCmd_ConvergenceDecide_AnOutputWriteFailureExits1",
		"TestCmd_ConvergenceDecide_AnUnreadablePolicyExits2",
		"TestCmd_ConvergenceDecide_BadInputExits10",
		"TestCmd_ConvergenceDecide_HumanTextNamesTheDecisionAndEveryReason",
		"TestCmd_ConvergenceDecide_TheL2ReplayLandsAtRoundThreeThroughRungTwo",
		"TestCmd_ConvergenceDecide_ThePolicysConvergenceBlockSetsTheBudget",
		"TestCmd_ConvergenceDecide_TodaysClaudeTierTableHasNoDeepToTopHeadroom",
		"TestCmd_Convergence_IsARegisteredVerb",
		"TestComposedApicoverGate_TargetRecipeEnforces",
		"TestComposedApicoverGate_WarningOnlyMissesNewUnnamedExport",
		"TestConsoleSinkThresholdHasOneHome",
		"TestCycleRunJourney_ALogoutThroughTheRealEntryEndsWithTheLoginSignal",
		"TestEmitLoopWave_ProjectsToTheLeafProducerWithOneRegistrar",
		"TestHandoffCheck_AFIFOFailuresFileDoesNotHangTheCheck",
		"TestHandoffCheck_ALinkedLedgerIsRefusedAndItsTargetIsNeverEchoed",
		"TestHandoffCheck_AnInvalidLedgerIsNamedAndExits1",
		"TestHandoffCheck_AnUnreadableInputExits2",
		"TestHandoffCheck_Cycle1946PrintsBlockedWithTheProtectedPath",
		"TestHandoffCheck_Cycle1950PrintsBlockedAndExits1",
		"TestHandoffCheck_DefaultsTheProjectRootFromTheEnvironment",
		"TestHandoffCheck_JSONExitFieldMatchesTheExitCodeOnEveryExit",
		"TestHandoffCheck_JSONNamesTheBlockedAsksAndPaths",
		"TestHandoffCheck_PassExitsZero",
		"TestHandoffCheck_UnmetAsksNameTheIdsToRetry",
		"TestHandoffCoverage_FailureFileProblemsAreIOErrors",
		"TestHandoffJudgeRunner_AFileThatCannotBeClearedIsAnErrorAndLaunchesNothing",
		"TestHandoffJudgeRunner_APlantedStaleFileIsNotReused",
		"TestHandoffJudgeRunner_ARequestThatCannotBuildIsAnError",
		"TestHandoffJudgeRunner_ASeatThatExitsNonZeroWithNoErrorIsAFault",
		"TestHandoffJudgeRunner_AtI8ShadowAValidFileRaisesNoDisagreement",
		"TestHandoffJudgeRunner_FaultsAreErrorsWithTheBasisKept",
		"TestHandoffJudgeRunner_TheResultRecordsTheBasisOfTheFilter",
		"TestHandoffJudge_EmptyWorktreeFallsBackToTheProjectRoot",
		"TestHandoffJudge_EnforceNeverLaunchesTheAuthorModelSeat",
		"TestHandoffJudge_Exit85BenchesTheSeatAndWalksToTheNextIndependentSeat",
		"TestHandoffJudge_JudgeTierReachesTheLaunchedSeat",
		"TestHandoffJudge_NoIndependentSeatLaunchesNothingAndIsRefused",
		"TestHandoffJudge_TheWalkerNeverStepsBelowBalanced",
		"TestHandoffJudge_TransientFaultRelaunchesInAFreshSession",
		"TestHandoffReviewCheck_NamesTheEvidenceThatDidNotResolve",
		"TestHandoffReviewCheck_ReadsTheLedgerOfTheCycleWorkspaceAndTheEvidenceOfTheWorktree",
		"TestHandoffShow_AMissingJudgeKeyPrintsNoJudgeLine",
		"TestHandoffShow_JSONListsEveryPairInPipelineOrder",
		"TestHandoffShow_ListsTheResultOfEachPair",
		"TestHandoffShow_PrintsTheJudgeSeatOutcomeAndBasis",
		"TestHandoff_AFileThatHoldsOnlyTheCheckRecordIsAnAbsentLedger",
		"TestHandoff_VerbsWriteNothingAndRepeatTheSameAnswer",
		"TestInboxCenterlessRootsArePinned",
		"TestLoopPreflightOptions_AFailedBootIsExplainedByTheUsageEvidence",
		"TestNewUsageProber_AnExhaustedFableWeekBenchesNoModelThroughTheProductionProber",
		"TestNewUsageProber_ReadsEachCLIsWindowsThroughItsManifestAndBenchesTheRightFamily",
		"TestNilSignalBridgeRootsAreExplicit",
		"TestNilSignalCenterRootsArePinned",
		"TestObserverAdapterConstructionsAreWired",
		"TestRecordLaneTimes_AFailedWriteWarns",
		"TestRecordLaneTimes_WritesTheMeasureThatTheRoutingHostReads",
		"TestRegistryPathSpelling_HasOneNonTestHome",
		"TestRootSignalCenter_EveryRootDefersItsCloser",
		"TestRootSignalCenter_EveryRootSubscribesThePublisher",
		"TestRootSignalCenter_NoRootDropsItsCloserAndEveryDepsLiteralCarriesIt",
		"TestRoutingConfigLoader_ConstructionSitesArePinned",
		"TestRunLoopChain_SetsBoundaryRefreshOnReExecStop",
		"TestRunPreWaveProbes_AFakeProbeThatReadsAgyExhaustedBenchesAgyBeforeTheWaveAdmitsALane",
		"TestRunPreWaveProbes_TheWaveBoundaryRecordsTheLaneTimeOnce",
		"TestT0Guard_EachCodeStringOfLanetimeIsARegisteredCode",
		"TestT0Guard_NoStepDecisionReadsAT0SignalOrBaseOf",
		"TestT0Guard_TheOutcomeAndHolderValuesOfLanetimeAreThoseTheWindowEmits",
		"TestUnobservedLedgerRootsArePinned",
		"TestWaveEngine_OneConstructionSite",
		"TestWaveLatency_ACycleRangeDerivesItsWindowFromTheCycles",
		"TestWaveLatency_ARangeWithNoRunDirWarnsInsteadOfPrintingZeros",
		"TestWaveLatency_AWaveReportsTheAverageLiveLanesAndThePhaseShares",
		"TestWaveLatency_AWaveWithAPIDCountsOnlyItsOwnLoopFromItsFirstSample",
		"TestWaveLatency_RefusesWhatItCannotRead",
		"TestWaveLatency_ReportsAPlaneThatCannotBeResolvedOrRead",
		"TestWaveLatency_TextNamesTheSlotUseThePhasesAndTheFamilies",
		"TestWaveLatency_TextSaysSoWhenNoPassExistsForAFamilyAndWhenThereIsNoSlotSample",
		"TestWaveLatency_TheFamilyMeasureCoversTheLastTwentyBuildsOfTheWholeHistoryNotTheWave",
		"TestWaveLatency_WarnsAboutMalformedOrchestrationLines",
		"TestWaveLatency_WithoutFlagsItReportsTheLatestWaveAndItsOpenEnd",
		"TestWaveLatency_WritesNothing",
		"TestWireBridgeStages_IsTheRootsOnlyStageForwarding",
	}},
	{Package: "./internal/bridge", Tests: []string{
		"TestAgentSandboxContract",
		"TestAgentSandboxContract_TheHostHoldsTheCredentialThatTheCellCannotRead",
		"TestAgentSandboxContract_TheSelfhealOrchestratorSeatHoldsN3AndN4",
		"TestCUJ_EachCorrectionCommandRunsInCell",
		"TestCompletionContractVocabulary_EveryRequestNamesItsContractByTheTypedConstant",
		"TestCompletionContractVocabulary_SpelledOnce",
		"TestDriverNames_AreBuiltOnlyByResolve",
		"TestLaunchOutcome_OneClassificationSite",
	}},
	{Package: "./internal/changedpkgs", Tests: []string{
		"TestCoveringTests_ReachableFromProduction",
		"TestDirectImporters_ReachableFromProduction",
	}},
	{Package: "./internal/ciparity", Tests: []string{
		"TestEnvExclusive_TheCIJobsTheBridgeBackstopNamesRunTheTmuxTier",
		"TestEnvExclusive_TheNotmuxMakeTargetRunsTheBridgeTiersUnderTheFloorTags",
	}},
	{Package: "./internal/committedset", Tests: []string{
		"TestDecisionBuckets_TheOneDeclarationOfTheDroppedAndSkipShippedWireTags",
		"TestPinFileRefs_OnlyTheListedPlacesOutsideCommittedsetNameThePinFile",
	}},
	{Package: "./internal/contractmutants", Tests: []string{
		"TestCLIContract_HarnessKillsEachMutantOfDossierShow",
	}},
	{Package: "./internal/coversplit", Tests: []string{
		"TestEverySplitTestPackageHasItsCoverEntry",
		"TestTestShards_EveryDeclaredShardSelectsATestOfItsPackage",
	}},
	{Package: "./internal/core", Tests: []string{
		"TestAgentSubprocessWriters_AllStampRunID",
		"TestAgentSubprocessWriters_SetIsClosed",
		"TestCarryoverLifecycle_OneConstructionSite",
		"TestCoreTests_NeverPinSharedTmpProjectRoot",
		"TestFailureDiagWriter_OneConstructionSite",
		"TestFailureLearningEngine_OneConstructionSite",
		"TestLoadTddKit_TheRealKitNamesExitedPIDForACopyOfItsBody",
		"TestLoadTddKit_TheRealKitNamesGoModuleDirForAModuleDirCopy",
		"TestNoDecisionLiteralOutsideDecider",
		"TestPhaseAdvisor_OneConstructionSite",
		"TestPhaseTimings_SingleWriter",
	}},
	{Package: "./internal/cycleoutcome", Tests: []string{
		"TestLaneScopeProjection_SingleWireShapeDeclaration",
	}},
	{Package: "./internal/gateregistry", Tests: []string{
		"TestEntries_EachHasItsFieldsAndAKnownPhase",
		"TestEntries_EachInputIsAnInventoryRowWithTheSameClass",
		"TestEverySignalCodeHasNonTestEmitter",
		"TestEveryStageKeyHasRegistryEntry",
		"TestLiveViolations_NamesAKeyWithNoEntryAndAPlainStringField",
		"TestNoStringTypedStageField",
		"TestRegistryRatchet",
		"TestShadowSignalCarriesWouldFields",
		"TestSignalViolations_NameEachBrokenShape",
		"TestStageEntries_AreWellFormed",
		"TestStageEntryProblems_FlagsEachMalformedShape",
		"TestViolationBaselineOnlyShrinks",
	}},
	{Package: "./internal/inboxbatch", Tests: []string{
		"TestNoProductionCodeCallsLoadDir",
	}},
	{Package: "./internal/inboxmover", Tests: []string{
		"TestNoProductionCodeWritesAnItemWeightOutsideTheLifecycleWriter",
		"TestOptionsMover_OneConstructionSite",
	}},
	{Package: "./internal/inboxmover/lifecycle", Tests: []string{
		"TestLifecycle_OnlyHostImportsTheLeaf",
	}},
	{Package: "./internal/isolation", Tests: []string{
		"TestRows_EachOwnerTestJudgesItsRowSoNoRowIsSilentlyDropped",
	}},
	{Package: "./internal/mainsource", Tests: []string{
		"TestEveryOriginReaderHasADisposition",
		"TestEveryWriterAndDoorHasADisposition",
	}},
	{Package: "./internal/phaseobserver", Tests: []string{
		"TestObserverEngine_OneConstructionSite",
	}},
	{Package: "./internal/phases/audit", Tests: []string{
		"TestArtifactNames_HaveOneProductionSpellingEach",
		"TestCIParityGates_OneConstructionSite",
		"TestDefectLedgerSeam_OneConstructionSite",
		"TestNullLedgerFacades_HaveNoProductionCaller",
	}},
	{Package: "./internal/phases/runner", Tests: []string{
		"TestVerdictEngine_OneConstructionSite",
	}},
	{Package: "./internal/phases/ship", Tests: []string{
		"TestFixtureGoMod_DeclaresTheRepoGoFloor",
		"TestLanding_OneConstructionSite",
	}},
	{Package: "./internal/poolrotation", Tests: []string{
		"TestNoDecisionBuiltOutsideTheDecider",
	}},
	{Package: "./internal/reachabilityprobe", Tests: []string{
		"TestBuildImportGraph_Named",
	}},
	{Package: "./internal/regressiontia", Tests: []string{
		"TestRegressionCorpus_CountsThePurePredicates",
	}},
	{Package: "./internal/subagent", Tests: []string{
		"TestSubagentRun_OneConstructionSite",
	}},
	{Package: "./internal/sysexec", Tests: []string{
		"TestBridgeDriverLaunchFuncs_EachNamesARealDriverFunction",
		"TestIsolationMatrix_N2_NoLLMSpawnOutsideTheBridgeLaunchAPI",
		"TestOnlyTheBridgeCallsARunnerWithAnLLMBinary",
		"TestOnlyTheBridgeStartsAnLLMBinary",
		"TestPipelineCode_StartsEveryProcessThroughCommand",
		"TestRunnerArity_IsTheParameterCountOfModelqueryRunner",
	}},
	{Package: "./internal/testaudit", Tests: []string{
		"TestTreeRatchet",
	}},
	{Package: "./internal/tmuxtest", Tests: []string{
		"TestEveryTmuxTestPackageUsesTheOrphanGuard",
	}},
	{Package: "./internal/treeidentity", Tests: []string{
		"TestTreeIdentity_TheScopeRuleAgreesWithChangedpkgs",
	}},
	{Package: "./test/structure", Tests: []string{
		"TestChangeDigestIsHashedOnlyInTheTreestateHome",
		"TestEveryGoTestArgvGoesThroughTheLaneBudget",
		"TestEveryMakeRunGoesThroughTheLaneBudget",
		"TestEveryPhaseRequestWithAWorktreeTakesTheFenceFromTheOneProjection",
		"TestEveryThirdPartyImportHasExactlyOneHome",
		"TestNoPollTimerInTheEventChannelSources",
		"TestNoTestPrintsAWholeProcessEnvironment",
		"TestNoTestRunsARawBareClone",
		"TestNoTrackedFileRegistersAnMCPServer",
		"TestOnlyTheTrailAdapterRunsTheTrailBinary",
		"TestParallelLanesAddingDistinctPackagesComposeInBothMergeOrders",
		"TestParallelLanesAddingOneIdenticalLineKeepOneLineInBothMergeOrders",
		"TestParallelLanesAddingOnePackageFailTheGuardInBothMergeOrders",
		"TestRegistryFilesHoldEachPackageOnce",
		"TestStructure_ProctreeAndFaketmuxRunNoPS",
		"TestTheCodeIndexAbstractionRunsNoProcessAndNamesNoBackend",
		"TestTheMCPConfigReaderOnlyReads",
		"TestTheTrailAdapterIsTheHomeThatRunsAProcess",
		"TestUnionMergesTriesBothOrders",
	}},
}

func ModuleDir(root string) string {
	return filepath.Join(root, "go")
}

func GateOn(gate string) bool {
	return gate != "" && gate != "off"
}

func PackRuns(gate, root string) (runs bool, note string) {
	if !GateOn(gate) {
		return false, ""
	}
	if dir := ModuleDir(root); modulePath(filepath.Join(dir, "go.mod")) != evolveLoopModule() {
		return false, fmt.Sprintf("%s does not declare %s, so the fixed scanner pack's guard suites are not in this tree; the pack is skipped", dir, evolveLoopModule())
	}
	if gate != "enforce" {
		return true, fmt.Sprintf("unknown stage %q — treating as enforce (a typo must not silently disable a red-main guard)", gate)
	}
	return true, ""
}

func modulePath(goMod string) string {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "module" {
			return strings.Trim(fields[1], "\"`")
		}
	}
	return ""
}
