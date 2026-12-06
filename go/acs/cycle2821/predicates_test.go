//go:build acs

package cycle2821

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runWaveLatencyBehavior(t *testing.T, testName string) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", "^"+testName+"$", "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("%s exit=%d: %v\n%s", testName, code, err, acsassert.OutputTail(stdout+stderr, 40))
	}
	if !strings.Contains(stdout, "--- PASS: "+testName) {
		t.Fatalf("%s did not run and pass in ./cmd/evolve:\n%s", testName, acsassert.OutputTail(stdout, 20))
	}
}

func TestC2821_001_AReplayOfWaves159To183GivesOneOpenAlertAndOneItem(t *testing.T) {
	runWaveLatencyBehavior(t, "TestLatencyBreach_AReplayOfWaves159To183GivesOneOpenAlertAndNotAnItemForEachWave")
}

func TestC2821_002_TheAlertNamesTheCauseFieldsAndTheNextAction(t *testing.T) {
	runWaveLatencyBehavior(t, "TestLatencyBreach_TheAlertNamesTheCauseFieldsOfTheBreachAndTheNextAction")
}

func TestC2821_003_ANewBreachInAnOpenAlertFilesNoItem(t *testing.T) {
	runWaveLatencyBehavior(t, "TestLatencyBreach_ANewBreachInAnOpenAlertFilesNoItemAndARerunChangesNothing")
}

func TestC2821_004_ARecoveryClosesTheAlertAndALaterRunOpensANewOne(t *testing.T) {
	runWaveLatencyBehavior(t, "TestLatencyBreach_ARecoveryClosesTheAlertAndALaterRunOfBreachesOpensANewOne")
}
