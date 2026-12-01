package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/phasetiming"
	"github.com/mickeyyaya/evolve-loop/go/internal/testaudit"
)

var resumedRepeatedPredicateFailure = strings.Replace(cycle1761Failure, "./acs/cycle10 ", "./acs/cycle9 ", 1)

func resumedAuditFinding() string {
	return auditFinding(testaudit.RowMissing, "acs/cycle9")
}

func correctResumedBuild(t *testing.T, failures []string) (*fakeRunner, error) {
	t.Helper()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "triage-decision.json"), []byte(oneCardDecision), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{name: string(PhaseBuild), verdict: VerdictFAIL}
	rv := resumedCorrector{
		o:      NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithReviewer(floorRejecting{failures: failures})),
		ctx:    context.Background(),
		scope:  phaseLeakScope{cycleState: CycleState{CycleID: 9, WorkspacePath: ws}, phase: PhaseBuild},
		cycle:  9,
		runner: runner,
		count:  func(_ Phase, r PhaseRequest) PhaseRequest { return r },
	}
	review := ReviewResult{Retry: true, Reason: "build handoff floor: " + strings.Join(failures, "\n"), Failures: failures}
	_, err := rv.correct(PhaseRequest{}, PhaseResponse{Phase: string(PhaseBuild), Verdict: VerdictFAIL}, review)
	return runner, err
}

func TestResumedBuild_ATestAuditFindingInTheCyclePredicatePackageRerunsTDDAtTheFirstRejection(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision})

	run.stderrHas(t, auditRerouteReason)
	if run.tdd.calls < 1 {
		t.Fatalf("TDD ran %d times; the resumed cycle must rerun TDD with the finding", run.tdd.calls)
	}
	if len(run.directives) < 2 || run.directives[0] != "" || run.directives[1] != "" {
		t.Errorf("Build directives = %q; the first rejection must spend no Build correction on a TDD-owned finding", run.directives)
	}
}

func TestResumedBuild_TheRerunTDDReceivesTheFindingAsItsBrief(t *testing.T) {
	t.Parallel()

	finding := resumedAuditFinding()
	run := runResumedWith(t, resumedSetup{failures: []string{finding}, decision: oneCardDecision})

	var briefed bool
	for _, cs := range run.storage.cycleStateLog {
		briefed = briefed || strings.Contains(cs.PredicateRepairBrief, finding)
	}
	if !briefed {
		t.Errorf("no persisted cycle state carried the finding %q as PredicateRepairBrief", finding)
	}
}

func TestResumedCorrector_TheHandBackIsTheDecisionOfTheFreshLoop(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		failure  string
		previous []string
	}{
		"a test-audit finding":         {failure: resumedAuditFinding()},
		"a predicate failure that sat": {failure: resumedRepeatedPredicateFailure, previous: []string{resumedRepeatedPredicateFailure}},
	} {
		_, err := correctResumedBuild(t, []string{c.failure})

		var handback tddHandback
		if !errors.As(err, &handback) {
			t.Fatalf("%s: err = %v, want a hand-back to TDD", name, err)
		}
		fresh := &cycleRun{o: NewOrchestrator(&fakeStorage{}, &fakeLedger{}, nil), cycle: 9}
		want, _ := fresh.tddReroute(PhaseBuild, &dispatchResult{}, tddOwnedFailures([]string{c.failure}, 9), c.previous)
		if !reflect.DeepEqual(handback.route, want) {
			t.Errorf("%s: resume route = %+v, fresh route = %+v; one rule decides for both", name, handback.route, want)
		}
	}
}

func TestResumedCorrector_AFindingThatTDDDoesNotOwnKeepsItsBuilderCorrections(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"a Builder package":        auditFinding(testaudit.RowMissing, "internal/core"),
		"another cycle":            auditFinding(testaudit.RowMissing, "acs/cycle8"),
		"a stale row of the cycle": auditFinding(testaudit.RowStale, "acs/cycle9"),
		"a formatting finding":     builderFileFinding,
	} {
		runner, err := correctResumedBuild(t, []string{line})

		var handback tddHandback
		if errors.As(err, &handback) || len(runner.requests) < 1 {
			t.Errorf("%s: err = %v, Build corrections = %d; the finding stays with Build", name, err, len(runner.requests))
		}
	}
}

func TestResumedBuild_ASpentRerouteInThePersistedStateKeepsTheFindingWithBuild(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision, reroutesSpent: maxPredicateReroutes})

	if run.tdd.calls != 0 || strings.Contains(run.stderr.String(), auditRerouteReason) {
		t.Errorf("TDD ran %d times with the cap spent in the cycle state; stderr = %q", run.tdd.calls, run.stderr.String())
	}
	if len(run.directives) < 2 || run.directives[1] == "" {
		t.Errorf("Build directives = %q; with the reroute spent Build takes the correction", run.directives)
	}
}

func TestResumedCorrector_ARefusedBlockerClaimOnATDDOwnedFindingIsSentBeforeTheHandBack(t *testing.T) {
	t.Parallel()
	fake := "BLOCKER protected-path " + breakerPath + ":76 I would rather not test this"

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding(), cycle1950Failure}, defects: []string{fake}, decision: oneCardDecision, env: laneEnv})

	if _, ok := run.signal(CodeBlockerRefused); !ok {
		t.Errorf("signals = %v; want %s before the hand-back", run.signals, CodeBlockerRefused)
	}
	if run.tdd.calls < 1 {
		t.Errorf("TDD ran %d times; the hand-back follows the refusal", run.tdd.calls)
	}
}

func TestTDDHandback_TheErrorNamesThePhaseAndTheRouteReason(t *testing.T) {
	t.Parallel()
	err := tddHandback{route: tddRoute{Reason: auditRerouteReason}, phase: PhaseBuild}

	got := err.Error()

	for _, want := range []string{string(PhaseBuild), auditRerouteReason} {
		if !strings.Contains(got, want) {
			t.Errorf("hand-back error %q lacks %q", got, want)
		}
	}
}

func TestResumedBuild_AFailedWriteOfTheCycleStateBeforeAPhaseStopsTheResumeBeforeItDispatches(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision, writeFailAt: 1})

	if run.err == nil {
		t.Fatal("the resume went on after the cycle state could not be written")
	}
	if run.dispatches != 0 {
		t.Errorf("Build dispatched %d times after its cycle state could not be written", run.dispatches)
	}
}

func TestResumedBuild_TheCapOfOneRerouteHoldsAcrossTheResumeAndIsPersisted(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision})

	if got := strings.Count(run.stderr.String(), auditRerouteReason); got != 1 {
		t.Errorf("the reroute fired %d times in one resume, want 1", got)
	}
	last := run.storage.cycleStateLog[len(run.storage.cycleStateLog)-1]
	if last.PredicateReroutes != maxPredicateReroutes {
		t.Errorf("persisted PredicateReroutes = %d, want %d", last.PredicateReroutes, maxPredicateReroutes)
	}
}

func TestResumedBuild_TheRerouteRecordsTheBuildOutcomeWithItsReason(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision})

	entries, err := phasetiming.Read(run.workspace)
	if err != nil {
		t.Fatalf("phase timing: %v", err)
	}
	var recorded bool
	for _, e := range entries {
		recorded = recorded || (e.Phase == string(PhaseBuild) && e.AbortReason == auditRerouteReason)
	}
	if !recorded {
		t.Errorf("phase timing entries = %+v; want a build entry with the reason %q", entries, auditRerouteReason)
	}
}

func TestResumedBuild_TheRerunTDDNamesBuildAsItsPreviousPhase(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision, from: PhaseTDD})

	if len(run.tdd.requests) < 2 {
		t.Fatalf("TDD received %d requests, want the resumed one and the rerun", len(run.tdd.requests))
	}
	if got := run.tdd.requests[len(run.tdd.requests)-1].PreviousPhase; got != string(PhaseBuild) {
		t.Errorf("TDD PreviousPhase = %q, want %q", got, PhaseBuild)
	}
}

func TestResumedBuild_TheHandBackKeepsThePhasesRunBeforeIt(t *testing.T) {
	t.Parallel()

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision, from: PhaseTDD})

	if len(run.result.PhasesRun) == 0 || run.result.PhasesRun[0] != PhaseTDD {
		t.Errorf("PhasesRun = %v, want the resumed TDD first, kept across the hand-back", run.result.PhasesRun)
	}
}

func TestClaimTDDRoute_SendsTheRefusalOnlyWhenARouteIsTaken(t *testing.T) {
	t.Parallel()
	owned := tddOwnedFailures([]string{resumedAuditFinding()}, 9)
	for name, c := range map[string]struct {
		owned     tddOwned
		claim     bool
		wantRoute bool
		wantSend  bool
	}{
		"a route with a claim":   {owned: owned, claim: true, wantRoute: true, wantSend: true},
		"a route with no claim":  {owned: owned, wantRoute: true},
		"no route with a claim":  {claim: true},
		"no route with no claim": {},
	} {
		var sink injectedStderr
		cr := &cycleRun{o: NewOrchestrator(&fakeStorage{}, &fakeLedger{}, nil, WithStderr(&sink)), cycle: 9, cs: CycleState{WorkspacePath: t.TempDir()}}

		_, ok := cr.claimTDDRoute(PhaseBuild, &dispatchResult{}, tddRouteInput{owned: c.owned, rounds: blockerRounds{Claim: c.claim}, refused: blockerStatement{fact: "the claim is refused", step: "fix it"}})

		if ok != c.wantRoute {
			t.Errorf("%s: route taken = %v, want %v", name, ok, c.wantRoute)
		}
		if sent := strings.Contains(sink.String(), "the claim is refused"); sent != c.wantSend {
			t.Errorf("%s: refusal sent = %v, want %v (stderr %q)", name, sent, c.wantSend, sink.String())
		}
	}
}

func TestResumedBuild_AFailedBoundaryCheckpointStopsTheResumeBeforeThePhaseDispatches(t *testing.T) {
	prior := ResumeBoundaryCheckpointer
	t.Cleanup(func() { ResumeBoundaryCheckpointer = prior })
	ResumeBoundaryCheckpointer = func(CycleState, string, time.Time) error { return errCheckpointRefused }

	run := runResumedWith(t, resumedSetup{failures: []string{resumedAuditFinding()}, decision: oneCardDecision, statePath: "state.json"})

	if !errors.Is(run.err, errCheckpointRefused) {
		t.Errorf("err = %v, want the checkpoint failure", run.err)
	}
	if run.dispatches != 0 {
		t.Errorf("build dispatched %d times; a failed checkpoint stops the resume first", run.dispatches)
	}
}

var errCheckpointRefused = errors.New("checkpoint refused")
