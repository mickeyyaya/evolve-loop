package core

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestFloorRetake_TreeFingerprintOfADirectoryThatIsNoRepositoryIsUnknown(t *testing.T) {
	t.Parallel()
	in := ReviewInput{Worktree: t.TempDir(), ProjectRoot: t.TempDir(), Cycle: 9201, Stderr: &strings.Builder{}}

	if got := floorTreeFingerprint(context.Background(), in.Worktree); got != "" {
		t.Fatalf("fingerprint = %q, want empty: no repository gives no tree identity", got)
	}
	if plan := in.planFloorRetake("./q", retakeRedOutput); plan.known() {
		t.Fatal("plan of an unknown tree is known, want a retake that no earlier run can settle")
	}
}

func TestFloorRetake_SkipSignalCarriesTheCodeTheClassAndTheFailedTests(t *testing.T) {
	t.Parallel()
	signals := signalcenter.New()
	in := ReviewInput{Signals: signals, Stderr: &strings.Builder{}, Cycle: 9202}

	in.emitFloorRetakeSkipped("./q", retakeRedOutput, floorRetakeStop{class: floorClassBudget, reason: "spent", fields: map[string]string{"budget": "3"}})

	events := signals.Recent()
	if len(events) != 1 || events[0].Code != CodeBuildFloorRetakeSkipped {
		t.Fatalf("signals = %+v, want one %s", events, CodeBuildFloorRetakeSkipped)
	}
	fields := events[0].Fields
	if fields["class"] != floorClassBudget || fields["budget"] != "3" || fields["pkg"] != "./q" || !strings.Contains(fields["tests"], "TestFlaky") {
		t.Fatalf("fields = %v, want the class, the budget, the label and the failed tests", fields)
	}
}
