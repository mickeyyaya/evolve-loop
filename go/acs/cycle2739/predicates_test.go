//go:build acs

package cycle2739

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	cmdPackage      = "./cmd/evolve"
	cmdChangedScope = "Bridge|Signals|WaveWatch|WaveStatus|CycleRecord|PrintFeed|WaveWatcher|WaveRun|RunWave"
)

var signalsTailFollowTests = []string{
	"TestSignalsTail_FollowIsAViewOverTheSignalsChannel",
	"TestSignalsTail_FollowOfAChannelArmsNoTimer",
	"TestSignalsTail_FollowOnAnEmptyChannelPrintsNothingAndEndsOnCancel",
	"TestSignalsTail_FollowNamesAGapOnStderrAndPrintsItNowhereElse",
	"TestSignalsTail_FollowFailuresExitTwo",
	"TestSignalsTail_FollowANewArmReplaysNothingAndNeverPrintsARecordTwice",
	"TestSignalsTail_FollowThroughTheCommandReadsTheRealSignalsChannelUpToTheSeal",
}

var waveWatchTests = []string{
	"TestWaveWatch_PrintsTheSameLinesFromChannels",
	"TestWaveWatch_ALostLoopExitsFour",
	"TestWaveWatch_AStaleOrHistoricalLossNeverExitsFour",
	"TestWaveWatch_ANewArmReplaysNothingAndNeverPrintsARecordTwice",
}

var bridgeWatchTests = []string{
	"TestBridgeWatch_FollowWakesOnTheFeedWithoutATicker",
	"TestBridgeWatch_FollowOfAFeedThatAppearsLaterPrintsItFromTheStart",
	"TestBridgeWatch_FollowFailuresExitTwoAndNameTheCommand",
}

var phaseWatchdogTests = []string{
	"TestPhaseWatchdog_WakesOnWritesAndKeepsOneDeadline",
	"TestPhaseWatchdog_NoWriteBeforeTheDeadlineGivesTheStallVerdictOnce",
	"TestPhaseWatchdog_AWriteDuringTheGraceNeverShortensItOrFiresAgain",
}

var changedCmdFuncs = []string{
	"cmdBridgeWatch", "bridgeWatchWith", "runBridgeWatchFollow", "printFeedFrom",
	"runSignals", "runSignalsTail", "printLanes", "readLane", "refreshWave", "printEvents", "printEvent",
	"runChannelTail", "runFollowTail", "followBatch", "liveWaveLanes", "sealEnds", "kernelTailEvents",
	"runWaveWatch", "poll", "pollSignals", "followNewerWave",
	"wait", "watchLoop", "consume", "onSignal", "emitPool", "writeFresh", "fresh", "printWaveEvent",
}

var changedPhaseWatchdogFuncs = []string{
	"kernelWaiter", "Run", "run", "trackPhase", "baseline", "warn", "nextDeadline", "activityFiles",
	"targets", "parentDirs", "isDir", "newestOf", "fireSequence", "waitGrace",
}

func runGo(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	if err != nil || code != 0 {
		t.Fatalf("go %s: exit %d, err %v\n%s\n%s", strings.Join(args, " "), code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 20))
	}
	return stdout
}

func namedTestsPass(t *testing.T, pkg string, names []string) {
	t.Helper()
	pattern := "^(" + strings.Join(names, "|") + ")$"
	verbose := runGo(t, "test", "-count=1", "-v", "-run", pattern, pkg)
	for _, name := range names {
		if !strings.Contains(verbose, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s\n%s", name, pkg, acsassert.OutputTail(verbose, 30))
		}
	}
}

func namedFuncsFullyCovered(t *testing.T, pkg, runFilter string, funcs []string) {
	t.Helper()
	profile := filepath.Join(t.TempDir(), "cover.out")
	args := []string{"test", "-count=1", "-coverprofile=" + profile}
	if runFilter != "" {
		args = append(args, "-run", runFilter)
	}
	runGo(t, append(args, pkg)...)
	table := runGo(t, "tool", "cover", "-func="+profile)
	for _, name := range funcs {
		pct, err := acsassert.FuncCoverage(table, name)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		if pct < 100.0 {
			t.Errorf("%s of %s has %.1f%% coverage, want 100%%", name, pkg, pct)
		}
	}
}

func TestC2739_001_SignalsTailFollowIsAViewOverTheSignalsChannelArmsNoTimerAndReplaysNothingOnANewArm(t *testing.T) {
	namedTestsPass(t, cmdPackage, signalsTailFollowTests)
}

func TestC2739_002_AWaveSignalsTailFollowEndsWhenEveryLiveLaneHasSealed(t *testing.T) {
	namedTestsPass(t, cmdPackage, []string{"TestSignalsTail_AWaveFollowEndsWhenEveryLiveLaneHasSealed"})
}

func TestC2739_003_WaveWatchPrintsItsLinesFromTheChannelsEndsOnALiveLossOnlyAndReplaysNothingOnANewArm(t *testing.T) {
	namedTestsPass(t, cmdPackage, waveWatchTests)
}

func TestC2739_004_BridgeWatchFollowWakesOnTheFeedAndArmsNoTicker(t *testing.T) {
	namedTestsPass(t, cmdPackage, bridgeWatchTests)
}

func TestC2739_005_ThePhaseWatchdogWakesOnWritesAndKeepsOneDeadline(t *testing.T) {
	namedTestsPass(t, "./internal/phasewatchdog", phaseWatchdogTests)
}

func TestC2739_006_TheCycleRecordStaysEqualToTheSignalsChannelOfItsCycle(t *testing.T) {
	namedTestsPass(t, cmdPackage, []string{"TestCycleRecord_EqualsTheSignalsChannelForTheCycle"})
}

func TestC2739_007_EveryChangedFunctionOfTheWatchVerbsInTheCommandPackageHasFullCoverage(t *testing.T) {
	namedFuncsFullyCovered(t, cmdPackage, cmdChangedScope, changedCmdFuncs)
}

func TestC2739_008_EveryChangedFunctionOfThePhaseWatchdogPackageHasFullCoverage(t *testing.T) {
	namedFuncsFullyCovered(t, "./internal/phasewatchdog", "", changedPhaseWatchdogFuncs)
}

func TestC2739_009_TheChangedFunctionsOfTheObserverPolicyThePhaseWatchdogCommandAndTheWaveEventHaveFullCoverage(t *testing.T) {
	namedFuncsFullyCovered(t, "./internal/policy", "", []string{"ObserverConfig"})
	namedFuncsFullyCovered(t, "./internal/cli/phasecmd", "", []string{"RunPhaseWatchdog"})
	namedFuncsFullyCovered(t, "./internal/wave", "", []string{"String"})
}
