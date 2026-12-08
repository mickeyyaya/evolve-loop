//go:build acs

package cycle2854

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func bridgeTestsPass(t *testing.T, names ...string) {
	t.Helper()
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     filepath.Join(acsassert.RepoRoot(t), "go", "internal", "bridge"),
		Package: ".",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}

func TestC2854_001_ASessionRemovedDuringABusyWaitEndsAsPaneLostWithinTwoTicks(t *testing.T) {
	bridgeTestsPass(t, "TestRunTmuxREPL_ASessionRemovedDuringABusyWaitEndsAsPaneLostWithinTwoTicks")
}

func TestC2854_002_AStagnantEdgeThenAMissingSessionEndsAsPaneLostWithinTwoTicks(t *testing.T) {
	bridgeTestsPass(t, "TestRunTmuxREPL_AStagnantEdgeThenAMissingSessionEndsAsPaneLostWithinTwoTicks")
}

func TestC2854_003_ThePaneLossRulesOfTheExistingWaitStillHold(t *testing.T) {
	bridgeTestsPass(t,
		"TestRunTmuxREPL_ATmuxServerKilledMidPhaseEndsTheDispatchAsPaneLostWithinOneLivenessInterval",
		"TestRunTmuxREPL_ACaptureFailureOnALiveSessionDoesNotEndTheDispatch",
		"TestRunTmuxREPL_OneTickWithoutTheSessionIsNotYetAPaneLoss",
		"TestRunTmuxREPL_ACancelDuringTheLossConfirmationEndsAsContextCancelledNeverPaneLost",
		"TestBootTimeout_ASessionGoneAtTheDeadlineReportsPaneLost",
	)
}

func TestC2854_004_ASessionRemovedWhileThePromptIsPastedEndsAsPaneLost(t *testing.T) {
	bridgeTestsPass(t, "TestRunTmuxREPL_ASessionRemovedWhileThePromptIsPastedEndsAsPaneLost")
}

func TestC2854_005_EveryGitProbeOfAWaitingCorrectionBuilderIsBounded(t *testing.T) {
	bridgeTestsPass(t, "TestRunTmuxREPL_EveryGitProbeOfAWaitingCorrectionBuilderIsBoundedSoAGoneSessionIsStillSeen")
}
