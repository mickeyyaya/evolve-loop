package integration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/acsrunner"
)

func TestExportedSymbolsAreNamedByAnExecutedAssertion(t *testing.T) {
	triggers := []FlushTrigger{TriggerNone, TriggerWaveEnd, TriggerCapReached, TriggerMaxAge, TriggerUnblocksQueuedWork, TriggerRiskyAlone}
	var seen []FlushTrigger
	for _, trigger := range triggers {
		if slices.Contains(seen, trigger) {
			t.Errorf("trigger %q repeats; each trigger must be a distinct value", trigger)
		}
		seen = append(seen, trigger)
	}
	if TriggerNone != "" {
		t.Errorf("TriggerNone = %q, want the empty trigger", TriggerNone)
	}

	policy := DefaultFlushPolicy()
	var decision FlushDecision = DecideFlush([]Deliverable{{ID: "a"}}, true, policy, decisionTime)
	if decision.Trigger != TriggerWaveEnd {
		t.Errorf("decision.Trigger = %q, want %q", decision.Trigger, TriggerWaveEnd)
	}
	if MinCap > MaxCap || DefaultCap < MinCap || DefaultCap > MaxCap {
		t.Errorf("bounds min %d default %d max %d are inconsistent", MinCap, DefaultCap, MaxCap)
	}
	if HalveCap(GrowCap(MinCap)) != MinCap {
		t.Errorf("HalveCap(GrowCap(MinCap)) = %d, want %d", HalveCap(GrowCap(MinCap)), MinCap)
	}
	if DefaultMaxAgeMinutes != policy.MaxAgeMinutes {
		t.Errorf("DefaultMaxAgeMinutes = %d, policy %d", DefaultMaxAgeMinutes, policy.MaxAgeMinutes)
	}

	d := Deliverable{
		ID:               "sample",
		InboxRank:        1,
		Deps:             []string{"upstream"},
		UnblocksCount:    2,
		VerificationCost: 3,
	}
	ordered := OrderDeliverables([]Deliverable{d})
	if len(ordered) != 1 || ordered[0].ID != "sample" {
		t.Errorf("OrderDeliverables = %+v, want sample", ordered)
	}
}

func TestIntegrationRecordExportsAreNamedByAnExecutedAssertion(t *testing.T) {
	t.Parallel()
	spy := &closerSpy{}
	a := Adopter{Closer: spy}
	if err := a.Closer.ClosePR(context.Background(), 5, "integration/w1-b1"); err != nil || len(spy.closed) != 1 {
		t.Errorf("ClosePR = %v, closed %v", err, spy.closed)
	}
	if IntegrationSchema == RecordSchema {
		t.Errorf("the integration schema %q must differ from the deliverable schema", IntegrationSchema)
	}
	if ErrStaleEpoch == nil || ErrBranchMoved == nil || ErrStaleEpoch == ErrBranchMoved {
		t.Error("the two adoption errors must be distinct and set")
	}
	refused := &RecordRefusedError{Member: "cycle 12", Path: "/tmp/deliverable-12.json"}
	if !errors.Is(refused, ErrRecordExists) || refused.Unwrap() != ErrRecordExists || len(refused.Error()) == 0 || refused.Member != "cycle 12" || refused.Path != "/tmp/deliverable-12.json" {
		t.Errorf("RecordRefusedError = %+v", refused)
	}
}

func TestConsoleTrainExportsAreNamedByAnExecutedAssertion(t *testing.T) {
	if MaxMoves < 1 {
		t.Errorf("MaxMoves = %d, want at least one recompose after main moves", MaxMoves)
	}
	if !(DeliverableRecord{Source: SourceConsolePR}).Console() || (DeliverableRecord{}).Console() {
		t.Error("Console reads the source of the record")
	}
	var gh GhFunc = func(_ context.Context, dir string, args ...string) (string, int, error) {
		return dir + " " + args[0], 7, nil
	}
	if out, code, err := gh(context.Background(), "d", "pr"); out != "d pr" || code != 7 || err != nil {
		t.Errorf("GhFunc = %q, %d, %v", out, code, err)
	}
	out := Outcome{Landed: []int{1}, Ejected: []int{2}}
	if len(out.Landed) != 1 || out.Ejected[0] != 2 {
		t.Errorf("Outcome fields inconsistent: %+v", out)
	}
	var host PRHost = &fakeHost{ready: []int{9}, headOIDs: map[int]string{9: "abc1234"}}
	if ready, err := host.Ready(context.Background()); err != nil || len(ready) != 1 || ready[0] != 9 {
		t.Errorf("PRHost.Ready = %v, %v", ready, err)
	}
	if oid, err := host.HeadOID(context.Background(), 9); err != nil || oid != "abc1234" {
		t.Errorf("PRHost.HeadOID = %q, %v", oid, err)
	}
	gitBoom := errors.New("git down")
	boomRepo := Repo{Git: func(context.Context, string, string, ...string) (string, error) {
		return "", gitBoom
	}}
	tr := Train{PullRefWait: 5 * time.Millisecond, Composer: Composer{Repo: boomRepo}, Sync: FetchSync{Repo: boomRepo}}
	if _, err := tr.Record(context.Background(), 9, nil); !errors.Is(err, gitBoom) {
		t.Errorf("Train.Record = %v, want %v", err, gitBoom)
	}
	ghHost := GhHost{CI: GhCI{Gh: func(context.Context, string, ...string) (string, int, error) {
		return `{"headRefOid":"def5678"}` + "\n", 0, nil
	}}}
	if oid, err := ghHost.HeadOID(context.Background(), 9); err != nil || oid != "def5678" {
		t.Errorf("GhHost.HeadOID = %q, %v", oid, err)
	}
	if ErrRunTimeout == nil || !strings.Contains(ErrRunTimeout.Error(), "timed out") {
		t.Errorf("ErrRunTimeout = %v, want timed out", ErrRunTimeout)
	}
	if DefaultRegisterWithin <= 2*time.Minute {
		t.Errorf("DefaultRegisterWithin = %v, want > 2m", DefaultRegisterWithin)
	}
	now := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	boundCI := GhCI{
		Gh: func(context.Context, string, ...string) (string, int, error) {
			return "[]\n", 0, nil
		},
		Settle: func(context.Context) error {
			now = now.Add(time.Minute)
			return nil
		},
		Now:            func() time.Time { return now },
		RegisterWithin: time.Minute,
	}
	var noRun *NoRunError
	if _, err := boundCI.Watch(context.Background(), PR{Tip: sha('a')}); !errors.Is(err, ErrNoRun) || !errors.As(err, &noRun) || noRun.Workflow == "" || noRun.Tip != sha('a') || noRun.Within != time.Minute {
		t.Errorf("Watch with RegisterWithin = %v, want ErrNoRun with bound 1m0s", err)
	}
	if noRun != nil {
		if !errors.Is(noRun.Unwrap(), ErrNoRun) {
			t.Errorf("NoRunError.Unwrap() = %v, want %v", noRun.Unwrap(), ErrNoRun)
		}
		if msg := noRun.Error(); !strings.Contains(msg, noRun.Within.String()) || !strings.Contains(msg, noRun.Tip) {
			t.Errorf("NoRunError.Error() = %q, want bound %s and tip %s", msg, noRun.Within, noRun.Tip)
		}
	}
	if msg := (&NoRunError{Workflow: "ci", Tip: sha('b')}).Error(); !strings.Contains(msg, sha('b')) || strings.Contains(msg, "within") {
		t.Errorf("NoRunError.Error() without bound = %q, want tip without within", msg)
	}
}

func TestBatchTestExportsAreNamedByAnExecutedAssertion(t *testing.T) {
	var test PackageTest = func(_ context.Context, tip, pkg string) (TestOutcome, error) {
		return TestOutcome{Green: tip == "tip" && pkg == "pkg", Output: pkg}, nil
	}
	if out, err := test(context.Background(), "tip", "pkg"); err != nil || !out.Green || out.Output != "pkg" {
		t.Errorf("PackageTest = %+v, %v", out, err)
	}
	var seen int
	var run PredicateRun = func(_ context.Context, _ string, cycle int) (acsrunner.Verdict, error) {
		seen = cycle
		return acsrunner.Verdict{}, nil
	}
	if _, err := run(context.Background(), "tip", 7); err != nil || seen != 7 {
		t.Errorf("PredicateRun saw cycle %d, %v", seen, err)
	}
	merged := LayerVerdict{Pass: true, Ran: []string{"a"}}.merge(LayerVerdict{Ran: []string{"b"}, Red: []string{"c"}})
	if !merged.Pass || !slices.Equal(merged.Ran, []string{"a", "b"}) || !slices.Equal(merged.Red, []string{"c"}) {
		t.Errorf("LayerVerdict.merge = %+v", merged)
	}
	if got := FailureLines("ok  \tpkg/a\t0.1s\n--- FAIL: TestX (0.00s)\n    x_test.go:1: bad\n"); got != "--- FAIL: TestX (0.00s)\n    x_test.go:1: bad\n" {
		t.Errorf("FailureLines = %q", got)
	}
	if _, err := (LocalCI{}).CarryBoundary("", ""); err == nil {
		t.Error("CarryBoundary without pack succeeded")
	}
}
