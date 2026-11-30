//go:build acs

package cycle2717

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var signalsTailFollowTests = []string{
	"TestSignalsTail_FollowIsAViewOverTheSignalsChannel",
	"TestSignalsTail_FollowOfAChannelArmsNoTimer",
	"TestSignalsTail_FollowOnAnEmptyChannelPrintsNothingAndEndsOnCancel",
	"TestSignalsTail_FollowNamesAGapOnStderrAndPrintsItNowhereElse",
	"TestSignalsTail_FollowFailuresExitTwo",
	"TestSignalsTail_FollowThroughTheCommandReadsTheRealSignalsChannelUpToTheSeal",
}

var signalsTailNoReplayTests = []string{
	"TestSignalsTail_FollowANewArmReplaysNothingAndNeverPrintsARecordTwice",
}

var waveWatchChannelTests = []string{
	"TestWaveWatch_PrintsTheSameLinesFromChannels",
	"TestWaveWatch_ALostLoopExitsFour",
	"TestWaveWatch_AStaleOrHistoricalLossNeverExitsFour",
}

var waveWatchNoReplayTests = []string{
	"TestWaveWatch_ANewArmReplaysNothingAndNeverPrintsARecordTwice",
}

var bridgeWatchFeedTests = []string{
	"TestBridgeWatch_FollowWakesOnTheFeedWithoutATicker",
	"TestBridgeWatch_FollowOfAFeedThatAppearsLaterPrintsItFromTheStart",
	"TestBridgeWatch_FollowFailuresExitTwoAndNameTheCommand",
}

var cycleRecordTests = []string{
	"TestCycleRecord_EqualsTheSignalsChannelForTheCycle",
}

var waveFollowLaneEndTests = []string{
	"TestSignalsTail_AWaveFollowEndsWhenEveryLiveLaneHasSealed",
}

var watchdogPollRetiredPolicyTests = []string{
	"TestObserverPolicy_TheWatchdogPollKeyIsRetiredWithItsReader",
	"TestObserverConfig_APolicyFileThatStillNamesTheRetiredKeyLoadsAndKeepsEveryOtherSetting",
}

var watchdogPollRetiredHelpTests = []string{
	"TestPhaseWatchdogHelp_NamesTheSettingsTheWatchdogReadsAndNoRetiredPollKey",
}

var watchdogWakeTests = []string{
	"TestPhaseWatchdog_WakesOnWritesAndKeepsOneDeadline",
	"TestPhaseWatchdog_NoWriteBeforeTheDeadlineGivesTheStallVerdictOnce",
	"TestPhaseWatchdog_AWriteDuringTheGraceNeverShortensItOrFiresAgain",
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

func everyFuncIsFullyCovered(t *testing.T, pkg, runFilter, sourcePrefix string, exempt ...string) {
	t.Helper()
	profile := filepath.Join(t.TempDir(), "cover.out")
	args := []string{"test", "-count=1", "-coverprofile=" + profile}
	if runFilter != "" {
		args = append(args, "-run", runFilter)
	}
	runGo(t, append(args, pkg)...)
	table := runGo(t, "tool", "cover", "-func="+profile)
	checked := 0
	for _, line := range strings.Split(table, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.Contains(fields[0], sourcePrefix) {
			continue
		}
		name := fields[1]
		if contains(exempt, name) {
			continue
		}
		pct, err := acsassert.FuncCoverage(table, name)
		if err != nil {
			t.Fatalf("%v", err)
		}
		checked++
		if pct < 100.0 {
			t.Errorf("%s of %s has %.1f%% coverage, want 100%%", name, sourcePrefix, pct)
		}
	}
	if checked == 0 {
		t.Fatalf("the cover table lists no function of %s:\n%s", sourcePrefix, acsassert.OutputTail(table, 20))
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestC2717_001_SignalsTailFollowIsAViewOverTheSignalsChannelAndArmsNoTimer(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", signalsTailFollowTests)
}

func TestC2717_002_SignalsTailFollowReplaysNothingOnANewArmAndNeverDuplicates(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", signalsTailNoReplayTests)
}

func TestC2717_003_PhaseWatchdogWakesOnWritesAndKeepsOneDeadline(t *testing.T) {
	namedTestsPass(t, "./internal/phasewatchdog", watchdogWakeTests)
}

func TestC2717_004_PhaseWatchdogPackageHasNoRegression(t *testing.T) {
	runGo(t, "test", "-count=1", "./internal/phasewatchdog")
}

func TestC2717_005_EverySignalsTailFunctionHasFullCoverage(t *testing.T) {
	everyFuncIsFullyCovered(t, "./cmd/evolve", "SignalsTail", "cmd/evolve/cmd_signals_tail")
}

func TestC2717_006_EveryPhaseWatchdogFunctionHasFullCoverage(t *testing.T) {
	everyFuncIsFullyCovered(t, "./internal/phasewatchdog", "", "phasewatchdog/phasewatchdog.go", "appendAbnormalEvent")
}

func namedFuncsFullyCovered(t *testing.T, pkg, runFilter string, funcs ...string) {
	t.Helper()
	profile := filepath.Join(t.TempDir(), "cover.out")
	runGo(t, "test", "-count=1", "-coverprofile="+profile, "-run", runFilter, pkg)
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

func TestC2717_007_WaveWatchPrintsItsLinesFromTheChannelsAndEndsOnTheLoopRecords(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", waveWatchChannelTests)
}

func TestC2717_008_WaveWatchOverEventChannelsReplaysNothingOnANewArmAndNeverDuplicates(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", waveWatchNoReplayTests)
}

func TestC2717_009_BridgeWatchFollowWakesOnTheFeedAndArmsNoTicker(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", bridgeWatchFeedTests)
}

func TestC2717_010_TheCycleRecordStaysEqualToTheSignalsChannelOfItsCycle(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", cycleRecordTests)
}

func TestC2717_011_AWaveSignalsTailFollowEndsWhenEveryLiveLaneHasSealed(t *testing.T) {
	namedTestsPass(t, "./cmd/evolve", waveFollowLaneEndTests)
}

func TestC2717_012_TheWatchdogPollPolicyKeyIsRetiredAndOldPolicyFilesStillLoad(t *testing.T) {
	namedTestsPass(t, "./internal/policy", watchdogPollRetiredPolicyTests)
}

func TestC2717_013_ThePhaseWatchdogHelpNamesNoRetiredPollKey(t *testing.T) {
	namedTestsPass(t, "./internal/cli/phasecmd", watchdogPollRetiredHelpTests)
}

func TestC2717_014_EveryWaveWatchEventFunctionAndTheBridgeFollowHaveFullCoverage(t *testing.T) {
	everyFuncIsFullyCovered(t, "./cmd/evolve", "WaveWatch|OpenWaveEvents", "cmd/evolve/cmd_wave_watch")
	namedFuncsFullyCovered(t, "./cmd/evolve", "BridgeWatch", "runBridgeWatchFollow")
}
