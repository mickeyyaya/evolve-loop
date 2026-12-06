//go:build acs

package cycle2807

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func requirePass(t *testing.T, pkg string, names ...string) {
	t.Helper()
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", pattern, pkg)
	if err != nil || code != 0 {
		t.Fatalf("go test %s exited %d (%v):\n%s\n%s", pkg, code, err, acsassert.OutputTail(out, 40), acsassert.OutputTail(errOut, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not pass in %s:\n%s", name, pkg, acsassert.OutputTail(out, 40))
		}
	}
}

func TestC2807_001_AShipPhaseLaneReleasesItsBareCellForAPendingTodo(t *testing.T) {
	requirePass(t, "./internal/orchestrator",
		"TestCellRelease_AShipPhaseLaneNoLongerBlocksAPendingTodoOnItsBareCell",
		"TestCellRelease_AShipWindowWaitingSignalOfALaneReleasesItsCellThroughTheOversight")
}

func TestC2807_002_ABuildPhaseLaneStillBlocksThePendingTodo(t *testing.T) {
	requirePass(t, "./internal/orchestrator", "TestCellRelease_ABuildPhaseLaneStillBlocksThePendingTodo")
}

func TestC2807_003_AReleasedLaneIsNotAdmittedTwiceAndItsFinalDiffFilesStayHeld(t *testing.T) {
	requirePass(t, "./internal/orchestrator",
		"TestCellRelease_AReleasedLaneIsAdmittedBesideOnceAndSignalsOnce",
		"TestCellRelease_ASecondLaneOnAFileOfTheFinalDiffIsHeldUntilTheFirstLands")
}

func TestC2807_004_TheReleaseSignalNamesHolderCellAndAdmittedTodo(t *testing.T) {
	requirePass(t, "./internal/orchestrator",
		"TestCellRelease_TheSignalNamesTheHolderTheFreedCellAndTheAdmittedTodo",
		"TestCellRelease_TheCodeIsRegisteredToTheLoopModule")
}

func TestC2807_005_TheProductionPoolCarriesThePhasesItsAdmitReads(t *testing.T) {
	requirePass(t, "./cmd/evolve", "TestOrchestratorPool_AShipPhaseLaneReleasesItsBareCellThroughThePoolsOwnAdmit")
}
