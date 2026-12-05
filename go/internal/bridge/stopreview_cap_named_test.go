package bridge

import (
	"testing"
	"time"
)

func TestStopReviewCap_CodeIsTheNamedSignalOfTheCap(t *testing.T) {
	t.Parallel()
	if string(CodeStopReviewCapReached) != stopReviewCapCode {
		t.Fatalf("CodeStopReviewCapReached = %q, want %q", CodeStopReviewCapReached, stopReviewCapCode)
	}
}

func TestStopReviewCap_AdmitsThreeRoundsThenRefusesUntilAFloorStep(t *testing.T) {
	t.Parallel()
	var c stopReviewCap
	for i := 0; i < maxBuildStopReviewRounds; i++ {
		if !c.admit(0, fixedCapTime) {
			t.Fatalf("round %d refused, want admitted", i+1)
		}
	}
	if c.admit(0, fixedCapTime) {
		t.Fatal("fourth round without a floor step admitted, want refused")
	}
	if !c.admit(1, fixedCapTime) {
		t.Fatal("round after a floor step refused, want admitted")
	}
	if got := len(c.report()); got != 1 {
		t.Fatalf("report rounds = %d, want 1 since the floor step", got)
	}
}

var fixedCapTime = time.Date(2026, 12, 4, 16, 54, 12, 0, time.UTC)
