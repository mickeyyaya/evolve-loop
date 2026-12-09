//go:build acs

package cycle2879

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const maxParams = 3

type target struct {
	dir      string
	files    []string
	names    []string
	required []string
}

var sentinelTargets = []target{
	{
		dir:      "internal/hostsentinel",
		files:    []string{"signals.go", "decide.go"},
		names:    []string{"emit", "due", "decideHold", "decideRelease"},
		required: []string{"emit", "due", "decideHold", "decideRelease"},
	},
	{
		dir:      "cmd/evolve",
		files:    []string{"cmd_loop_sentinel.go", "cmd_loop_sentinel_reader.go", "cmd_loop_pool.go"},
		names:    []string{"observe", "read", "rollingPool"},
		required: []string{"rollingPool"},
	},
}

type signature struct {
	where  string
	name   string
	params int
	bools  []string
}

func paramCount(fields *ast.FieldList) int {
	if fields == nil {
		return 0
	}
	n := 0
	for _, f := range fields.List {
		if len(f.Names) == 0 {
			n++
			continue
		}
		n += len(f.Names)
	}
	return n
}

func boolParams(fields *ast.FieldList) []string {
	var out []string
	if fields == nil {
		return out
	}
	for _, f := range fields.List {
		if id, ok := f.Type.(*ast.Ident); ok && id.Name == "bool" {
			for _, n := range f.Names {
				out = append(out, n.Name)
			}
			if len(f.Names) == 0 {
				out = append(out, "_")
			}
		}
	}
	return out
}

func signaturesIn(t *testing.T, path string, names []string) []signature {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []signature
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.FuncDecl:
			if want[v.Name.Name] {
				out = append(out, signature{where: filepath.Base(path), name: v.Name.Name, params: paramCount(v.Type.Params), bools: boolParams(v.Type.Params)})
			}
		case *ast.StructType:
			for _, f := range v.Fields.List {
				ft, ok := f.Type.(*ast.FuncType)
				if !ok {
					continue
				}
				for _, id := range f.Names {
					if want[id.Name] {
						out = append(out, signature{where: filepath.Base(path), name: id.Name, params: paramCount(ft.Params), bools: boolParams(ft.Params)})
					}
				}
			}
		}
		return true
	})
	return out
}

func collect(t *testing.T, moduleDir string, tg target) []signature {
	t.Helper()
	var out []signature
	for _, f := range tg.files {
		out = append(out, signaturesIn(t, filepath.Join(moduleDir, tg.dir, f), tg.names)...)
	}
	return out
}

func requireFound(t *testing.T, tg target, sigs []signature) {
	t.Helper()
	found := map[string]bool{}
	for _, s := range sigs {
		found[s.name] = true
	}
	for _, r := range tg.required {
		if !found[r] {
			t.Errorf("%s: no declaration named %s in %v: a removed function must not pass the rule by absence", tg.dir, r, tg.files)
		}
	}
}

func flagViolations(sigs []signature) []string {
	var out []string
	for _, s := range sigs {
		if len(s.bools) > 0 {
			out = append(out, s.where+": "+s.name+" takes bool flag argument(s) "+strings.Join(s.bools, ","))
		}
	}
	return out
}

func widthViolations(sigs []signature) []string {
	var out []string
	for _, s := range sigs {
		if s.params > maxParams {
			out = append(out, s.where+": "+s.name+" takes "+strconv.Itoa(s.params)+" parameters, the limit is "+strconv.Itoa(maxParams))
		}
	}
	return out
}

func TestC2879_001_NoNamedSentinelFunctionTakesABoolFlagArgument(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	for _, tg := range sentinelTargets {
		sigs := collect(t, moduleDir, tg)
		requireFound(t, tg, sigs)
		for _, v := range flagViolations(sigs) {
			t.Errorf("RED: %s", v)
		}
	}
}

func TestC2879_002_NoNamedSentinelFunctionTakesMoreThanThreeParameters(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	for _, tg := range sentinelTargets {
		sigs := collect(t, moduleDir, tg)
		requireFound(t, tg, sigs)
		for _, v := range widthViolations(sigs) {
			t.Errorf("RED: %s", v)
		}
	}
}

func TestC2879_003_TheGCRunCancellableFlagIsNotABoolFieldOrABoolArgument(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	path := filepath.Join(moduleDir, "internal/cli/gccmd/cmd_gc.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	foundRun, foundScope := false, false
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.TypeSpec:
			st, ok := v.Type.(*ast.StructType)
			if v.Name.Name != "gcRun" || !ok {
				return true
			}
			foundRun = true
			for _, f := range st.Fields.List {
				id, isIdent := f.Type.(*ast.Ident)
				if !isIdent || id.Name != "bool" {
					continue
				}
				for _, name := range f.Names {
					if name.Name == "cancellable" {
						t.Errorf("RED: gcRun.cancellable is still a bool flag field; use a strategy value")
					}
				}
			}
		case *ast.FuncDecl:
			if v.Name.Name != "RunCacheScope" {
				return true
			}
			foundScope = true
			if bools := boolParams(v.Type.Params); len(bools) > 0 {
				t.Errorf("RED: RunCacheScope still takes bool flag argument(s) %v, the source of gcRun.cancellable", bools)
			}
		}
		return true
	})
	if !foundRun || !foundScope {
		t.Errorf("gcRun found=%v RunCacheScope found=%v in %s: neither may vanish", foundRun, foundScope, path)
	}
}

func TestC2879_004_TheSignatureCheckerFlagsABoolFlagAndAFourthParameter(t *testing.T) {
	dir := t.TempDir()
	badSource := "package p\n\ntype ports struct {\n\tread func(a int, full bool) error\n}\n\nfunc due(a, b, c, d int) bool { return true }\n\nfunc observe(x int, flag, other bool) {}\n\nfunc fine(a, b, c int) {}\n"
	path := filepath.Join(dir, "bad.go")
	if err := os.WriteFile(path, []byte(badSource), 0o644); err != nil {
		t.Fatal(err)
	}
	sigs := signaturesIn(t, path, []string{"read", "due", "observe", "fine"})
	flags := flagViolations(sigs)
	widths := widthViolations(sigs)
	sort.Strings(flags)
	if len(flags) != 2 {
		t.Errorf("want 2 bool-flag violations (read, observe), got %v", flags)
	}
	if len(widths) != 1 || !strings.Contains(widths[0], "due") {
		t.Errorf("want exactly the 4-parameter due flagged, got %v", widths)
	}
	for _, s := range sigs {
		if s.name == "fine" && (len(s.bools) != 0 || s.params != 3) {
			t.Errorf("a clean 3-parameter function was misread: %+v", s)
		}
	}
}

func runPreserved(t *testing.T, pkg string, names ...string) {
	t.Helper()
	pattern := "^(" + strings.Join(names, "|") + ")$"
	acsassert.GoTests(t, acsassert.GoTestSpec{Package: pkg, Pattern: pattern, Names: names})
}

const modulePath = "github.com/mickeyyaya/evolve-loop/go/"

func TestC2879_005_TheHostSentinelDecideAndPublishTestsStillPass(t *testing.T) {
	runPreserved(t, modulePath+"internal/hostsentinel",
		"TestDecide_EmitsOneFindingForEachCrossedThreshold",
		"TestDecide_AHealthyHostGivesNothing",
		"TestDecide_UnreadValuesCrossNoThreshold",
		"TestDecide_ADiskBetweenFloorAndWarnGivesTheWarnSignal",
		"TestDecide_ARepeatInsideRepeatSecondsEmitsNothing",
		"TestDecide_ASecondBandRepeatsAtOnce",
		"TestDecide_APersistentOrphanFindingStartsNoRelease",
		"TestDecide_ADiskUnderWarnStartsOneReleaseThenWaitsForRepeat",
		"TestDecide_AnOverCapCacheStartsARelease",
		"TestDecide_ANoProgressReleaseBlocksTheNextRunUntilTheReadingGrows",
		"TestDecide_ANoProgressReleaseBlocksTheDiskFindingUntilFreeFalls",
		"TestDecide_ADiskThatRecoveredPastWarnStartsANewEpisodeAtAHigherFree",
		"TestDecide_ACacheThatRecoveredUnderItsCapStartsANewEpisodeAtASmallerSize",
		"TestDecide_ARecoveryToExactlyTheWarnLineOrTheCapEndsTheBackoff",
		"TestDecide_AReleaseThatFreesExactlyNoProgressBytesIsProgress",
		"TestDecide_AnUnreadCacheKeepsTheCacheBackoff",
		"TestDecide_AReleaseThatFreesEnoughClearsTheBackoff",
		"TestDecide_TheHoldSetsBelowTheFloorKeepsBetweenAndClearsAtWarn",
		"TestDecide_AHoldPastHoldMaxEmitsOneStuckAndKeepsTheHold",
		"TestDecide_AClearedHoldCanGoStuckAgainOnTheNextHold",
		"TestDecide_DoesNotMutateTheStateItReceives",
		"TestDecide_ARepeatedCacheFindingInsideRepeatSecondsEmitsNothing",
		"TestState_DeferReleaseLetsTheNextDecisionRelease",
		"TestEveryCodeIsRegisteredUnderTheHostModule",
		"TestAnnounce_FindingsGoOutWithTheirSeverityAndKind",
		"TestAnnounce_ShadowRecordsTheReleaseAndHoldAndRunsNothing",
		"TestAnnounce_ShadowRecordsTheClearOfTheHold",
		"TestAnnounce_EnforceSignalsTheLaneHoldAndTheStuckIncident",
		"TestPublish_ReleasedSkippedAndBlindCarryTheirFields",
		"TestPublish_ANilPublisherDropsTheEvent",
		"TestPublish_TheHoldAndReleaseRecordersCarryTheirFieldsAndKinds",
		"TestScopes_NameTheTwoStepsOfTheCacheScope",
		"TestFinding_CarriesItsCodeReasonAndFields",
		"TestBlindAfter_IsTheThreeSamplesInARowThatTheOperatorDocsPromise",
	)
}

func TestC2879_006_TheFleetHoldPoolTestsStillPass(t *testing.T) {
	runPreserved(t, modulePath+"internal/fleet",
		"TestPool_HoldWithNoRunningLaneStartsNothingAndDoesNotReturn",
		"TestPool_ACancelWhileHeldWithNoLaneReturns",
		"TestPool_HaltedWhileHeldWithNoLaneReturnsAfterTheNextWake",
		"TestPool_ACappedPoolWhileHeldWithNoLaneReturns",
		"TestPool_HoldLetsRunningLanesFinishAndStartsNoOtherLane",
		"TestPool_TheHoldTransitionsOnceAtTheStartAndOnceAtTheClear",
		"TestPool_AHoldedSlotReportsIdleWithTheHoldFlag",
		"TestPool_AClosedWakeChannelIsIgnoredAndNeverSpinsTheFill",
		"TestFloorHold_SetStoresTheStateAndWakesOnce",
		"TestPool_AClearWithAnEmptyListResuppliesAndStartsTheNewTodo",
		"TestPool_AClearBetweenTheFirstFillAndTheLoopStillStartsTheTodo",
		"TestRunPool_AHoldAtTheStartAndAfterAKickEmitsOneHeldTransitionPerState",
		"TestRunPool_AFullPoolEmitsNoHeldTransition",
	)
}

func TestC2879_007_TheCmdEvolveSentinelAndRollingPoolTestsStillPass(t *testing.T) {
	runPreserved(t, modulePath+"cmd/evolve",
		"TestSentinel_ShadowStageReleasesNothingAndRecordsWhatItWouldRelease",
		"TestSentinel_ShadowRecordsAWouldHoldAndSetsNoHold",
		"TestSentinel_AHeldGCLeaseSkipsOnceAndTheNextTickInsideRepeatEmitsNone",
		"TestSentinel_AReleaseThatRanReportsFreedAndRemeasuredBytes",
		"TestSentinel_AFailedReleaseIsReportedAsASkipWithTheFailure",
		"TestSentinel_ANoProgressReleaseStartsNoSecondRunUntilTheReadingGrows",
		"TestSentinel_DiskUnderTheFloorHoldsAndAboveWarnClears",
		"TestSentinel_AHoldPastHoldMaxEmitsOneStuckIncidentAndKeepsTheHold",
		"TestSentinel_TheFirstSampleReadsOnlyFreeDiskAndHoldsBeforeTheFirstLaunch",
		"TestSentinel_EveryTenthTickIsAFullReading",
		"TestSentinel_AFailedSampleWarnsOnceAndTheNextGoodSampleActs",
		"TestSentinel_TheBlindSignalComesAtTheThirdFailureInARowAndAgainAfterEachRecovery",
		"TestSentinel_TheFirstSampleDefersAnEnforcedReleaseToTheFirstTick",
		"TestSentinel_StopsWithTheLoopAndLeavesNoTask",
		"TestSentinel_AStopFunctionAloneEndsTheTask",
		"TestSentinel_TheTickerUsesTheIntervalOfThePolicy",
		"TestSentinel_TheRecordLineCarriesTheSampleAndTheHoldState",
		"TestSentinel_AFailedRecordWarnsOnce",
		"TestSentinelConfig_ReadsTheThresholdsOfTheGCPolicy",
		"TestSentinel_RunsUnderBothPoolRunnersAndAHoldStopsNewLanesInEach",
		"TestSentinelReader_FreeDiskIsTheMinimumOverTheThreeVolumes",
		"TestSentinelReader_ALightTickReadsOnlyFreeDisk",
		"TestSentinelReader_AFullTickReadsTheCacheAndBothCounts",
		"TestSentinelReader_TheCacheDirJoinsTheVolumesOnlyOnceKnown",
		"TestSentinelPortsFor_FillsEachMissingPortFromProductionAndKeepsTheInjectedOnes",
		"TestMidWaveRunOver_RunCacheRunsTheCacheScopeWithWiredDeps",
		"TestProductionSentinelPorts_TheReleaseRunsTheCacheScopeUnderTheGCLease",
		"TestRollingPool_KeepsTheFixedBacklogAndNeverAsksForResupply",
		"TestRollingPool_TellsEachLaneWhereTheLiveWidthLives",
	)
}

func TestC2879_008_TheMidWaveCancelTestsStillPass(t *testing.T) {
	runPreserved(t, modulePath+"internal/cli/gccmd",
		"TestMidWave_LeavesLiveResourcesInPlace",
		"TestMidWave_RunsOnlyCacheScope",
		"TestMidWave_AHeldGCLeaseSkipsWithoutWaitingOrRemoving",
		"TestMidWave_AStopDuringARunReturnsInTheBudgetAndCancelsTheChild",
		"TestMidWave_AStopBetweenTheStepsSkipsTheTempStep",
		"TestMidWave_RemeasuresTheCacheAfterTheTrim",
		"TestMidWave_FreedBytesIsTheFreeDiskDelta",
		"TestCacheScope_RunsExactlyTheStepsThatTheSentinelAnnounces",
	)
}
