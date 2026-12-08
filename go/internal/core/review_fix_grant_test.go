package core

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/codereview"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func enforcing(cr *cycleRun, maxRounds int) {
	cr.o.workflowConfig.CodeReviewRepair = policy.JudgeRepairConfig{Stage: "enforce", Threshold: "MEDIUM", MaxRounds: maxRounds}
}

func TestReviewFixGrant_OnlyAContinueWithinTheRoundBudgetGrantsARound(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		decision string
		round    int
		want     int
	}{
		{"continue", "Continue", 2, 2},
		{"land", "Land", 1, 0},
		{"stop", "Stop", 1, 0},
		{"history fault", codereview.DecisionHistory, 1, 0},
	}
	for _, c := range cases {
		if got := reviewFixGrant(codereview.RoundDecision{Decision: c.decision}, c.round); got != c.want {
			t.Errorf("%s = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestReviewRepair_AnEnforcedGrantPersistsPendingFixRoundAcrossAReloadAndSchedulesBuild(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t, "scout", "build")
	enforcing(cr, 3)
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	back := reloaded(t, cr)
	if back.ReviewRepair.Pending() != 1 {
		t.Fatalf("persisted pending = %+v, want fix round 1 after the first review", back.ReviewRepair)
	}
	if cr.scheduledNext != PhaseBuild {
		t.Fatalf("scheduledNext = %q, want build", cr.scheduledNext)
	}
	next, err := cr.o.resolveResumeNext(back, Phase(codereview.PhaseName), VerdictPASS)
	if err != nil || next != PhaseBuild {
		t.Fatalf("resume after the grant = %q (err %v), want build", next, err)
	}
}

func TestResumeNext_AGrantedFixRoundBeatsAPlanThatSkipsStraightToAudit(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t, "scout", "build", codereview.PhaseName)
	enforcing(cr, 3)
	writeFileAt(t, filepath.Join(cr.cs.WorkspacePath, "routing-plan.json"),
		`[{"phase":"build","run":true},{"phase":"code-review","run":true},{"phase":"audit","run":true}]`)
	review := Phase(codereview.PhaseName)
	planned, err := cr.o.resolveResumeNext(cr.cs, review, VerdictPASS)
	if err != nil || planned != PhaseAudit {
		t.Fatalf("resume without a grant = %q (err %v), want the plan successor audit", planned, err)
	}
	cr.cs.ReviewRepair = cr.cs.ReviewRepair.WithPendingFixRound(1)
	granted, err := cr.o.resolveResumeNext(cr.cs, review, VerdictPASS)
	if err != nil || granted != PhaseBuild {
		t.Fatalf("resume with a granted round = %q (err %v), want build", granted, err)
	}
}

func TestReviewRepair_ARoundPastMaxRoundsEarnsNoGrantAndClearsThePendingRound(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t, "scout", "build")
	enforcing(cr, 1)
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	cr.cs = reloaded(t, cr)
	cr.scheduledNext = ""
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	if got := reloaded(t, cr).ReviewRepair.Pending(); got != 0 || cr.scheduledNext != "" {
		t.Fatalf("pending = %d, scheduledNext = %q, want no grant for round 2 with max_rounds 1", got, cr.scheduledNext)
	}
}

func TestReviewRepair_AShadowDecisionNeverSchedulesAnEdgeNorPersistsAGrant(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t, "scout", "build")
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	if cr.scheduledNext != "" || reloaded(t, cr).ReviewRepair.Pending() != 0 {
		t.Fatalf("shadow scheduled %q with pending %d, want nothing", cr.scheduledNext, reloaded(t, cr).ReviewRepair.Pending())
	}
	cr.cs.ReviewRepair = cr.cs.ReviewRepair.WithPendingFixRound(2)
	if next, ok := cr.o.decideAfterReview(cr.cs, Phase(codereview.PhaseName)); ok {
		t.Fatalf("shadow decideAfterReview = %q, want inert even with a stale pending round", next)
	}
	plain := cr.cs
	plain.ReviewRepair = nil
	withPending, err1 := cr.o.resolveResumeNext(cr.cs, Phase(codereview.PhaseName), VerdictPASS)
	without, err2 := cr.o.resolveResumeNext(plain, Phase(codereview.PhaseName), VerdictPASS)
	if withPending != without || err1 != nil || err2 != nil {
		t.Fatalf("shadow resume = %q (%v), want the same as with no pending round: %q (%v)", withPending, err1, without, err2)
	}
}

func TestDecideAfterReview_OnlyTheReviewPhaseWithAPendingRoundRoutes(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t)
	enforcing(cr, 3)
	cs := CycleState{}
	cs.ReviewRepair = cs.ReviewRepair.WithPendingFixRound(1)
	if next, ok := cr.o.decideAfterReview(cs, PhaseAudit); ok {
		t.Fatalf("audit routed to %q, want none", next)
	}
	if next, ok := cr.o.decideAfterReview(CycleState{}, Phase(codereview.PhaseName)); ok {
		t.Fatalf("no pending round routed to %q, want none", next)
	}
	if next, ok := cr.o.decideAfterReview(cs, Phase(codereview.PhaseName)); !ok || next != PhaseBuild {
		t.Fatalf("pending round = %q, %v, want build", next, ok)
	}
}

func TestDecisionOnlyEdge_TheReviewReentryEdgesAreRefusedToTheRouter(t *testing.T) {
	t.Parallel()

	review := Phase(codereview.PhaseName)
	for _, to := range []Phase{PhaseBuild, PhaseTDD} {
		if !decisionOnlyEdge(review, to) {
			t.Errorf("code-review→%s must be decision-only", to)
		}
	}
	if decisionOnlyEdge(review, PhaseAudit) || decisionOnlyEdge(PhaseBuild, review) {
		t.Error("the forward edges around code-review must stay open to the router")
	}
	cr, _ := reviewHarness(t)
	if cr.o.transitionLegal(review, PhaseBuild) {
		t.Error("the router must not propose code-review→build")
	}
}

func TestReviewRepair_AGrantServesOneReviewSoAFailedReviewAfterItClearsThePendingRound(t *testing.T) {
	t.Parallel()

	for _, verdict := range []string{VerdictFAIL, VerdictSKIPPED} {
		cr, _ := reviewHarness(t, "scout", "build")
		enforcing(cr, 3)
		complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
		cr.cs = reloaded(t, cr)
		cr.scheduledNext = ""
		complete(t, cr, Phase(codereview.PhaseName), verdict)
		if got := reloaded(t, cr).ReviewRepair.Pending(); got != 0 || cr.scheduledNext != "" {
			t.Errorf("%s review after a grant: pending = %d, scheduledNext = %q, want none", verdict, got, cr.scheduledNext)
		}
	}
}

func TestReviewRepair_AShadowFailedReviewLeavesTheStateBytesUnchanged(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t, "scout", "build")
	before := cr.cs.ReviewRepair
	complete(t, cr, Phase(codereview.PhaseName), VerdictFAIL)
	if got := reloaded(t, cr).ReviewRepair; !reflect.DeepEqual(got, before) {
		t.Fatalf("shadow FAIL review state = %+v, want %+v", got, before)
	}
}

func TestClearReviewGrant_OnlyAnEnforcedReviewClearsThePendingRound(t *testing.T) {
	t.Parallel()

	cr, _ := reviewHarness(t, "scout", "build")
	enforcing(cr, 3)
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	cr.cs = reloaded(t, cr)
	complete(t, cr, PhaseBuild, VerdictPASS)
	if got := reloaded(t, cr).ReviewRepair.Pending(); got != 1 {
		t.Fatalf("pending after non-review phase = %d, want 1", got)
	}
	cr.cs = reloaded(t, cr)
	cr.o.workflowConfig.CodeReviewRepair.Stage = "shadow"
	complete(t, cr, Phase(codereview.PhaseName), VerdictFAIL)
	if got := reloaded(t, cr).ReviewRepair.Pending(); got != 1 {
		t.Fatalf("pending after shadow failed review = %d, want 1", got)
	}
}

func TestReviewRepair_TheReviewBudgetIsTheOnlyRoundLimitSoTheDecisionAndTheGrantAgree(t *testing.T) {
	t.Parallel()

	cr, events := reviewHarness(t, "scout", "build")
	cr.o.workflowConfig.Convergence.MaxFixRounds = 3
	enforcing(cr, 1)
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	cr.cs = reloaded(t, cr)
	cr.scheduledNext = ""
	complete(t, cr, Phase(codereview.PhaseName), VerdictPASS)
	rounds := roundEvents(*events)
	last := rounds[len(rounds)-1]
	if got := reloaded(t, cr).ReviewRepair.Pending(); got != 0 || cr.scheduledNext != "" {
		t.Fatalf("pending = %d, scheduledNext = %q, want no grant past max_rounds 1", got, cr.scheduledNext)
	}
	if last.Fields["decision"] == "Continue" {
		t.Fatalf("round 2 signal = %+v, want a decision other than Continue when no round is granted", last)
	}
}
