//go:build acs

package cycle2800

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	noTestsMarker    = "no tests to run"
	bridgePackage    = "./internal/bridge"
	outcomePackage   = "./internal/bridge/launchoutcome"
	committedPackage = "./internal/committedset"
	projectionPkg    = "./internal/cycleoutcome"
)

func runBridgeTests(t *testing.T, names ...string) {
	t.Helper()
	runPackageTests(t, bridgePackage, names...)
}

func runPackageTests(t *testing.T, pkg string, names ...string) {
	t.Helper()
	filter := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, runErr := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-v", "-run", filter, pkg)
	out := stdout + stderr
	if code != 0 || runErr != nil || strings.Contains(out, noTestsMarker) {
		t.Fatalf("go test -run %s exit=%d err=%v\n%s", filter, code, runErr, acsassert.OutputTail(out, 40))
	}
	for _, name := range names {
		if !strings.Contains("\n"+out, "\n--- PASS: "+name+" ") {
			t.Errorf("%s did not report PASS:\n%s", name, acsassert.OutputTail(out, 40))
		}
	}
}

func TestC2800_001_TheFourthBuildRoundWithoutAFloorStepIsRefusedAndEscalatesAsCapability(t *testing.T) {
	runBridgeTests(t,
		"TestStopReviewCap_FourthRoundWithoutAFloorStepIsRefusedAndEscalatesAsCapability",
		"TestStopReviewCap_AFloorStepOfAnotherCycleDoesNotResetTheCount",
		"TestStopReviewCap_OnlyTheBuildPhaseIsCapped",
	)
}

func TestC2800_002_RoundsEndedByAFloorStepResetTheCount(t *testing.T) {
	runBridgeTests(t,
		"TestStopReviewCap_FloorStepAfterEveryRoundResetsTheCount",
		"TestStopReviewCap_AFloorStepMidwayShiftsTheWindowByTheRoundsBeforeIt",
	)
}

func TestC2800_003_TheEscalationCarriesTheWorktreeAndTheItem(t *testing.T) {
	runBridgeTests(t,
		"TestStopReviewCap_TheEscalationCarriesTheWorktreeAndTheItem",
		"TestStopReviewCap_ALaneWithoutAScopeFileStillCarriesItsWorktree",
	)
}

func TestC2800_004_TheEscalationEmitsOneSignalNamingTheCycleTheRoundsAndTheirTimes(t *testing.T) {
	runBridgeTests(t, "TestStopReviewCap_TheEscalationEmitsOneSignalNamingTheCycleTheRoundsAndTheirTimes")
}

func TestC2800_005_TheEscalationReadsTheLaneItemsThroughTheHostPinReader(t *testing.T) {
	runBridgeTests(t, "TestLaneItemIDs_TheHostRecordWinsOverAForgedScopeFile")
	runPackageTests(t, committedPackage, "TestPinFileRefs_OnlyTheListedPlacesOutsideCommittedsetNameThePinFile")
	runPackageTests(t, projectionPkg, "TestLaneScopeProjection_SingleWireShapeDeclaration")
}

func TestC2800_006_TheCappedBuildExitIsACapabilityCauseNotAnInfraTeardown(t *testing.T) {
	runBridgeTests(t,
		"TestStopReviewCap_TheCappedExitNamesTheCapCauseOnTheArtifactTimeoutMarker",
		"TestStopReviewCap_AReviewStopThatIsNotACapKeepsTheReviewStopCause",
	)
	runPackageTests(t, outcomePackage,
		"TestStopReviewCap_IsAKnownCauseThatIsNotAnInfraTeardown",
		"TestStopReviewCap_AnOrdinaryReviewStopStaysAnInfraTeardown",
	)
}
