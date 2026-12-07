//go:build acs

package cycle2831

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runNamedTests(t *testing.T, pkg string, names ...string) string {
	t.Helper()
	moduleDir := acsassert.GoModuleDir(t)
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(moduleDir, "go", "test", "-count=1", "-v", "-run", pattern, pkg)
	out := stdout + stderr
	if err != nil || code != 0 {
		t.Fatalf("RED: go test %s -run %s exit=%d err=%v\n%s", pkg, pattern, code, err, acsassert.OutputTail(out, 25))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s:\n%s", name, pkg, acsassert.OutputTail(out, 25))
		}
	}
	return out
}

func TestC2831_001_ClassifySeatNamesAWaitOnTheVerificationLockAndKeepsBlockedWithoutIt(t *testing.T) {
	runNamedTests(t, "./internal/bridge/panestream",
		"TestSeatHealth_ClassifySeatNamesAWaitOnTheVerificationLock",
		"TestSeatHealth_TheWaitingStateIsNamedWaitingOnLock",
		"TestSeatHealth_ClassifySeatNamesOneStatePerFactSet",
		"TestSeatHealth_StringNamesEachStateAndNoOtherValue")
}

func TestC2831_002_TheSeatHealthReaderGivesWaitingOnLockForTheNoteAndBlockedForNoNoteAndNoOutput(t *testing.T) {
	runNamedTests(t, "./cmd/evolve",
		"TestWaveStatus_SeatHealth_ASeatWhoseTailShowsTheLockWaitNoteReadsWaitingOnLock",
		"TestWaveStatus_SeatHealth_ASeatWithNoNoteAndNoOutputReadsBlocked",
		"TestWaveStatus_SeatHealth_APaneAtItsPromptWithNoDeliverableReadsBlocked")
}

func TestC2831_003_WaveStatusTextPrintsTheWaitingLabelForSuchASeat(t *testing.T) {
	runNamedTests(t, "./cmd/evolve",
		"TestWaveStatus_SeatHealth_TheTextStatusPrintsTheWaitingLabelForSuchASeat")
}

func TestC2831_004_ADeliverableAndADeadSessionOutrankTheLockWaitNote(t *testing.T) {
	runNamedTests(t, "./cmd/evolve",
		"TestWaveStatus_SeatHealth_ADeliverableOutranksTheLockWaitNote",
		"TestWaveStatus_SeatHealth_ADeadSessionKeepsItsZombieStateWhateverItsLastPaneSaid")
}
