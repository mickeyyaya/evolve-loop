//go:build acs

package cycle2683

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func TestC2683_001_BM25RanksByRarityLengthAndStepWithStableTieBreak(t *testing.T) {
	names := []string{
		"TestBM25_RareTermOutranksCommonTerm",
		"TestBM25_TieBreaksByConfidenceThenID",
		"TestBM25_LengthNormalizationFollowsB",
		"TestBM25_DefaultParamsAndOutOfRangeFallback",
		"TestBM25_StepMatchRanksWithoutTerms",
		"TestBM25_ZeroScoreExcludedAndRecallKBounds",
		"TestBM25_DedupsByIDFirstRootWins",
		"TestBM25_EmptyCorpusAndNoTermsReturnEmptyNoError",
		"TestBM25_CancelledContextReturnsWrappedError",
		"TestBM25_DeterministicAcrossRuns",
		"TestBM25_SatisfiesKBInterface",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_002_RRFFusesRankedListsWithKSixtyAndSentinelErrors(t *testing.T) {
	names := []string{
		"TestRRF_DefaultKIsSixty",
		"TestRRF_SingleListKeepsOrderDedupsAndDropsEmptyIDs",
		"TestRRF_DocumentInTwoListsOutranksSingleListLeader",
		"TestRRF_KChangesTheOrder",
		"TestRRF_ListOrderDoesNotChangeFusedOrder",
		"TestRRF_TieBreaksByBestRankThenID",
		"TestRRF_ReturnedLessonComesFromFirstListWithID",
		"TestRRF_NoInputsReturnsNil",
		"TestRRF_FusedKBSentinelErrors",
		"TestRRF_FusedKBFusesTruncatesAndPropagatesSourceError",
		"TestRRF_FusedKBDefaultsNonPositiveRecallAndK",
		"TestRRF_FusedKBOverBM25AndFileKBIsDeterministic",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_003_RankerStageIsSelectedByPolicyDataAndUnknownStagesAreRefused(t *testing.T) {
	names := []string{
		"TestNewKB_StageSelectionByData",
		"TestNewKB_Refusals",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
	policyNames := []string{
		"TestResearchConfig_RankerStageAbsentStaysEmpty",
		"TestResearchConfig_RankerStagePassesThroughTrimmed",
		"TestResearchConfig_RankerStageDoesNotChangeOtherFields",
		"TestResearchConfig_RankerStageBindsFromPolicyFileAndPassesStrictKeys",
		"TestResearchConfig_RankerStageJSONTag",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/policy",
		Pattern: "^(" + strings.Join(policyNames, "|") + ")$",
		Names:   policyNames,
	})
}

func TestC2683_004_ShadowRecordsBothListsAndTheCallerGetsTheCurrentResult(t *testing.T) {
	names := []string{
		"TestShadow_ReturnsCurrentResultAndRecordsBothLists",
		"TestShadow_CandidateErrorIsRecordedNotReturned",
		"TestShadow_SinkErrorIsKeptNotReturned",
		"TestShadow_CurrentErrorReturnedUnchangedAndWritesNoRecord",
		"TestShadow_ConstructorRefusals",
		"TestShadow_NDJSONSinkAppendsOneLinePerRecord",
		"TestShadow_NDJSONSinkReportsUnwritablePath",
		"TestShadow_StageShadowPlanKeepsFileKBResultAndLogsBothRankers",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_005_CycleWiringBuildsTheStageKBFromPolicyAndKeepsThePlanOnFileKB(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./cmd/evolve",
		Pattern: "^(TestCycleKB_DefaultsToFileKBAndWritesNoShadowLog|TestCycleKB_ShadowStagePlanKeepsFileKBResultAndRecordsBothRankers|TestCycleKB_UnknownStageWarnsAndFallsBackToFileKB|TestCycleKB_ShadowSinkFailureWarnsAndKeepsPlanResult)$",
		Names: []string{
			"TestCycleKB_DefaultsToFileKBAndWritesNoShadowLog",
			"TestCycleKB_ShadowStagePlanKeepsFileKBResultAndRecordsBothRankers",
			"TestCycleKB_UnknownStageWarnsAndFallsBackToFileKB",
			"TestCycleKB_ShadowSinkFailureWarnsAndKeepsPlanResult",
		},
	})
}

func TestC2683_006_FlipToTheNewRankerIsADataRuleOverRecallAndMRRMargins(t *testing.T) {
	names := []string{
		"TestFlip_BeatsBaselineIsADataRule",
		"TestFlip_FlipMarginRoundTripsAsJSONData",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_007_GoldSetMeasuresBothRankersWhileTheShadowPlanScoreEqualsTheBaseline(t *testing.T) {
	names := []string{
		"TestGoldSet_ShadowStageMeasuresBothRankersAndPlanScoreEqualsBaseline",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_008_GraphKBTurnsKbgraphLessonNeighboursIntoARankedKBList(t *testing.T) {
	names := []string{
		"TestGraphKB_AddsLessonNeighboursOfTheSeedsAndNothingElse",
		"TestGraphKB_SeedAbsentFromGraphIsKeptWithoutNeighbours",
		"TestGraphKB_NeighbourThatIsAlsoASeedAppearsOnce",
		"TestGraphKB_CapsAtRecallKKeepingTheTopSeed",
		"TestGraphKB_RefusalsAndSeedErrors",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_009_ShadowCandidateFusesBM25WithTheKbgraphNeighbourListAndPlanStaysOnFileKB(t *testing.T) {
	names := []string{
		"TestNewKB_ShadowStageRequiresTheGraphSource",
		"TestNewKB_ShadowCandidateFusesBM25WithTheKbgraphNeighbourList",
		"TestNewCandidateKB_IsTheListTheShadowRecords",
		"TestNewKB_StageSelectionByData",
		"TestNewKB_Refusals",
		"TestShadow_StageShadowPlanKeepsFileKBResultAndLogsBothRankers",
		"TestGoldSet_ShadowStageMeasuresBothRankersAndPlanScoreEqualsBaseline",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_010_CycleWiringBuildsTheProjectGraphForTheShadowStageOnly(t *testing.T) {
	names := []string{
		"TestCycleKB_ShadowCandidateReachesLessonNeighboursThroughTheProjectGraph",
		"TestCycleKB_ProjectGraphFailureWarnsAndFallsBackToFileKB",
		"TestCycleKB_DefaultStageDoesNotBuildTheGraph",
		"TestCycleKB_ShadowStagePlanKeepsFileKBResultAndRecordsBothRankers",
		"TestCycleKB_ShadowSinkFailureWarnsAndKeepsPlanResult",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./cmd/evolve",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_011_FlipMarginIsRecordedDataAndJudgeFlipAppliesItToBothGoldScores(t *testing.T) {
	names := []string{
		"TestFlipMargin_LoadsFromRecordedData",
		"TestFlipMargin_RepoRecordsAPositiveMargin",
		"TestJudgeFlip_AppliesTheMarginToBothGoldScores",
		"TestJudgeFlip_PropagatesScoringErrorsAndRefusesNilRankers",
		"TestFlipDecision_JSONKeys",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/research",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2683_012_KBRecallFlipVerbIsTheProductionCallerOfTheBoundaryRule(t *testing.T) {
	names := []string{
		"TestKBRecallFlip_ReportsTheRecordedMarginAndAMarginConsistentDecision",
		"TestKBRecallFlip_TextOutputNamesTheDecision",
		"TestKBRecallFlip_RefusesWithoutARecordedMargin",
		"TestKBUsage_NamesTheFlipVerb",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./cmd/evolve",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}
