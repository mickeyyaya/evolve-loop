//go:build acs

package cycle2806

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runNamed(t *testing.T, pkg, tags string, race bool, names ...string) {
	t.Helper()
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: pkg,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
		Tags:    tags,
		Race:    race,
	})
}

func runShipwindow(t *testing.T, names ...string) {
	t.Helper()
	runNamed(t, "./internal/shipwindow", "", true, names...)
}

func runShip(t *testing.T, tags string, names ...string) {
	t.Helper()
	runNamed(t, "./internal/phases/ship", tags, false, names...)
}

func TestC2806_001_ALandingHolderThatBeatsIsNotBrokenAtMaxHoldAndIsLostAfterTheLandGrace(t *testing.T) {
	runShipwindow(t,
		"TestHeartbeatCap_ALandingHolderThatBeatsIsNotBrokenAtMaxHold",
		"TestHeartbeatCap_AHolderThatMarkedLandingAfterTheCapStaysLost",
		"TestHeartbeatCap_TheLandGraceHasOneDefaultHome",
	)
}

func TestC2806_002_AHolderThatDoesNotBeatOrIsNotLandingIsStillBrokenAtMaxHold(t *testing.T) {
	runShipwindow(t,
		"TestHeartbeatCap_AHolderThatIsNotLandingIsBrokenAtMaxHold",
		"TestHeartbeatCap_AHolderThatDoesNotBeatIsBrokenByAWaiterAtMaxHoldEvenWhenLanding",
	)
}

func TestC2806_003_ALeaseLostBeforeTheLandStepLeavesNoDeliveredRecord(t *testing.T) {
	runShip(t, "integration", "TestLandLostLease_ALeaseLostBeforeTheLandStepDeliversNoRecord")
}

func TestC2806_004_TheBreakSignalCarriesTheStepTheHolderWasIn(t *testing.T) {
	runShipwindow(t,
		"TestHeartbeatCap_TheLostErrorNamesTheStepOfTheHolder",
		"TestHeartbeatCap_MarkLandingWithoutALeaseInTheContextChangesNothing",
	)
	runShip(t, "", "TestShipWindowLost_TheSignalCarriesTheStepOfTheHolder")
}

func TestC2806_005_TheShipLandingItselfMarksTheLandStepOnTheHeldLease(t *testing.T) {
	runShip(t, "integration", "TestLandLostLease_ALiveLeaseDeliversAndTheLandStepSparesItAtTheCap")
}
