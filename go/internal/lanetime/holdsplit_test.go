package lanetime

import (
	"fmt"
	"testing"
)

func decisionLine(minute, pid, recheckMS int) string {
	return sig(minute, 0, pid, "phase.outcome", "", CodeIdenticalRebaseShadow, map[string]string{"recheck_ms": fmt.Sprint(recheckMS)})
}

func landLine(minute, pid int) string {
	return sig(minute, 0, pid, "ship.warning", "ship", CodeShipLandStarted, nil)
}

func TestHoldSplit_TheRebaseGatesShipTryAndLandPartsAddUpToTheHold(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		decisionLine(12, 5, 480000),
		landLine(20, 5),
		releaseLine(21, 5, "recovery", 1260000, "released"),
		grantLine(30, 5, "recovery", 1000, "acquired"),
		decisionLine(31, 5, 30000),
		releaseLine(35, 5, "recovery", 300000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	want := HoldSplit{Holds: 2, Known: 2, HoldS: 1560, RebaseS: 270, GatesS: 510, ShipTryS: 720, LandS: 60}
	if got != want {
		t.Errorf("hold split = %+v, want %+v", got, want)
	}
	if parts := got.RebaseS + got.GatesS + got.ShipTryS + got.LandS; parts != got.HoldS {
		t.Errorf("parts add up to %v, the hold is %v", parts, got.HoldS)
	}
}

func TestHoldSplit_AHoldWithNoDecisionReportsItsSplitAsUnknown(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		releaseLine(10, 5, "recovery", 600000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	if want := (HoldSplit{Holds: 1, Unknown: 1}); got != want {
		t.Errorf("hold split = %+v, want %+v: no part is guessed without a decision", got, want)
	}
}

func TestHoldSplit_ARecordThatDoesNotFitTheHoldIsUnknownAndOtherHoldsAreIgnored(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{
		"the land stamp lies after the release": {
			grantLine(0, 5, "recovery", 1, "acquired"), decisionLine(2, 5, 1000), landLine(20, 5),
			releaseLine(10, 5, "recovery", 600000, "released"),
		},
		"the decision lies after the release": {
			grantLine(0, 5, "recovery", 1, "acquired"), decisionLine(20, 5, 1000),
			releaseLine(10, 5, "recovery", 600000, "released"),
		},
		"the decision lies before the grant": {
			grantLine(5, 5, "recovery", 1, "acquired"), decisionLine(2, 5, 1000),
			releaseLine(10, 5, "recovery", 300000, "released"),
		},
		"the hold time is unreadable": {
			grantLine(0, 5, "recovery", 1, "acquired"), decisionLine(2, 5, 1000),
			sig(10, 0, 5, "ship.warning", "ship", CodeShipWindowReleased, map[string]string{"holder": "recovery", "hold_ms": "x", "outcome": "released"}),
		},
	}
	for name, lines := range cases {
		got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit
		if want := (HoldSplit{Holds: 1, Unknown: 1}); got != want {
			t.Errorf("%s: hold split = %+v, want %+v", name, got, want)
		}
	}
	ignored := []string{
		grantLine(0, 5, "ship", 1, "acquired"), landLine(1, 5), releaseLine(5, 5, "ship", 300000, "released"),
		releaseLine(6, 5, "recovery", 1000, "released"),
		grantLine(7, 5, "recovery", 1, "acquired"), decisionLine(8, 5, 1000), decisionLine(9, 5, 5), landLine(9, 5), landLine(9, 5),
	}
	if got := baseOfDir(t, map[int][]string{1: ignored}).HoldSplit; got != (HoldSplit{}) {
		t.Errorf("hold split = %+v, want none: a ship hold, a release with no grant and an unreleased hold carry no split", got)
	}
}

func checkPasses(w ShipWindow, name string) bool {
	for _, c := range w.Checks {
		if c.Name == name {
			return c.Pass
		}
	}
	return false
}

func TestHoldSplit_AReleaseFromAnotherProcessClosesNoHoldAndTheReportAgreesWithItsOrphanCheck(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		decisionLine(2, 5, 1000),
		releaseLine(10, 6, "recovery", 600000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines})

	if checkPasses(got, "release_has_grant") {
		t.Fatalf("checks = %+v, want the release of another process to be an orphan", got.Checks)
	}
	if got.HoldSplit != (HoldSplit{}) {
		t.Errorf("hold split = %+v, want none: the orphan release closed no hold, so no split may come from it", got.HoldSplit)
	}
}

func TestHoldSplit_ADecisionFromAnotherProcessBelongsToNoHold(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		decisionLine(2, 6, 1000),
		releaseLine(10, 5, "recovery", 600000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	if want := (HoldSplit{Holds: 1, Unknown: 1}); got != want {
		t.Errorf("hold split = %+v, want %+v", got, want)
	}
}

func TestHoldSplit_ALandStampFromAnotherProcessMovesNoPart(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		decisionLine(2, 5, 0),
		landLine(5, 6),
		releaseLine(10, 5, "recovery", 600000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	if want := (HoldSplit{Holds: 1, Known: 1, HoldS: 600, RebaseS: 120, ShipTryS: 480}); got != want {
		t.Errorf("hold split = %+v, want %+v", got, want)
	}
}

func TestHoldSplit_TheGatesTimeNeverExceedsTheTimeToTheDecision(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		decisionLine(1, 5, 120000),
		releaseLine(10, 5, "recovery", 600000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	if want := (HoldSplit{Holds: 1, Known: 1, HoldS: 600, GatesS: 60, ShipTryS: 540}); got != want {
		t.Errorf("hold split = %+v, want %+v: a gates time of 120 s cannot fit in the 60 s before the decision", got, want)
	}
}

func TestHoldSplit_OnlyTheFirstDecisionAndTheFirstLandStampOfAHoldCount(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		decisionLine(2, 5, 60000),
		decisionLine(4, 5, 120000),
		landLine(5, 5),
		landLine(8, 5),
		releaseLine(10, 5, "recovery", 600000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	if want := (HoldSplit{Holds: 1, Known: 1, HoldS: 600, RebaseS: 60, GatesS: 60, ShipTryS: 180, LandS: 300}); got != want {
		t.Errorf("hold split = %+v, want %+v", got, want)
	}
}

func TestHoldSplit_ADecisionWhoseGatesTimeIsMissingOrUnreadableMakesTheHoldUnknown(t *testing.T) {
	t.Parallel()
	for name, fields := range map[string]map[string]string{
		"missing":    nil,
		"unreadable": {"recheck_ms": "x"},
	} {
		lines := []string{
			grantLine(0, 5, "recovery", 1000, "acquired"),
			sig(2, 0, 5, "phase.outcome", "", CodeIdenticalRebaseShadow, fields),
			releaseLine(10, 5, "recovery", 600000, "released"),
		}

		got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

		if want := (HoldSplit{Holds: 1, Unknown: 1}); got != want {
			t.Errorf("%s: hold split = %+v, want %+v: no part is guessed", name, got, want)
		}
	}
}

func TestHoldSplit_ASecondGrantWhileAHoldIsOpenKeepsBothHoldsInTheCount(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(0, 5, "recovery", 1000, "acquired"),
		grantLine(1, 5, "recovery", 1000, "acquired"),
		decisionLine(2, 5, 0),
		releaseLine(10, 5, "recovery", 600000, "released"),
		releaseLine(20, 5, "recovery", 1140000, "released"),
	}

	got := baseOfDir(t, map[int][]string{1: lines}).HoldSplit

	if want := (HoldSplit{Holds: 2, Known: 1, Unknown: 1, HoldS: 1140, RebaseS: 60, ShipTryS: 1080}); got != want {
		t.Errorf("hold split = %+v, want %+v", got, want)
	}
}
