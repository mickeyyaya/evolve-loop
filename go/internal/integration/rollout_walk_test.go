package integration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration/landqueue"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func measuredPool(pool, decided int, mutate func(*WaveRecord)) WaveRecord {
	members := map[int]MemberState{}
	var cycles []int
	for i := 1; i <= decided; i++ {
		members[pool+i] = MemberState{Status: MemberComposed}
		cycles = append(cycles, pool+i)
	}
	verify := landqueue.Verify{
		ID: "b1", Role: landqueue.RoleMain, Members: cycles, Tree: "tree-" + strconv.Itoa(pool),
		DeciderVersion: versionV, Outcome: landqueue.OutcomeGreen, Promoted: true,
		OpenedAt: measureAt, StartedAt: measureAt, EndedAt: measureAt.Add(time.Minute),
	}
	rec := cleanRecord(pool)
	rec.Members = members
	rec.LastCycle = pool + decided + 2
	rec.Queue = &landqueue.State{Verifies: []landqueue.Verify{verify}}
	if mutate != nil {
		mutate(&rec)
	}
	return rec
}

func countWith(t *testing.T, version func() (string, error), recs ...WaveRecord) (Readiness, *memChain, string) {
	t.Helper()
	c := newMemChain()
	s, root := sealedStore(t, c)
	for _, rec := range recs {
		mustWrite(t, s, rec)
	}
	count := countOf(root, c, s)
	count.Version = version
	return count.Count(context.Background(), s.Pools()), c, root
}

func atVersion(v string) func() (string, error) { return func() (string, error) { return v, nil } }

func barItem(t *testing.T, r Readiness, name string) BarItem {
	t.Helper()
	for _, item := range r.Bar {
		if item.Name == name {
			return item
		}
	}
	t.Fatalf("the bar has no item %q: %+v", name, r.Bar)
	return BarItem{}
}

func TestAT13_AZeroValueReadinessRefusesEnforce(t *testing.T) {
	t.Parallel()
	r := gatedEnforceRig(5)
	r.d.Clean = func() Readiness { return Readiness{} }
	var refusal *RolloutError
	if err := r.d.Check(); !errors.As(err, &refusal) {
		t.Fatalf("Check = %v, want a RolloutError", err)
	}
	if len(refusal.Bar) != 4 {
		t.Fatalf("the refusal names %d bar items, want the 4 that nobody evaluated: %+v", len(refusal.Bar), refusal.Bar)
	}
}

func TestAT13_TwoCleanPoolsWithNoVerifyCountZeroAndTheRefusalSaysNotMeasured(t *testing.T) {
	t.Parallel()
	got, _, _ := countWith(t, atVersion(versionV), cleanRecord(1), cleanRecord(2))
	if len(got.Clean) != 0 {
		t.Fatalf("clean = %v, want none", got.Clean)
	}
	for pool := 1; pool <= 2; pool++ {
		if reason := got.Excluded[pool]; !strings.Contains(reason, "not measured: 0 decided members") {
			t.Errorf("pool %d reason = %q", pool, reason)
		}
	}
	r := gatedEnforceRig(5)
	r.d.Clean = func() Readiness { return got }
	err := r.d.Check()
	var refusal *RolloutError
	if !errors.As(err, &refusal) || len(refusal.Clean) != 0 || refusal.Need != RolloutNeed {
		t.Fatalf("Check = %v", err)
	}
	for pool := 1; pool <= 2; pool++ {
		if !strings.Contains(refusal.Excluded[pool], "not measured") {
			t.Errorf("the refusal gives pool %d the reason %q", pool, refusal.Excluded[pool])
		}
	}
}

func TestAT13_AVerifyOfNoVersionOrAnotherVersionCountsZero(t *testing.T) {
	t.Parallel()
	for name, version := range map[string]string{"another version": "v0", "no version": ""} {
		rec := func(pool int) WaveRecord {
			return measuredPool(pool, 3, func(r *WaveRecord) { r.Queue.Verifies[0].DeciderVersion = version })
		}
		got, _, _ := countWith(t, atVersion(versionV), rec(1), rec(2))
		if len(got.Clean) != 0 || !strings.Contains(got.Excluded[1], "not measured") {
			t.Errorf("%s: clean %v excluded %v", name, got.Clean, got.Excluded)
		}
	}
}

func TestAT13_AVersionErrorIsAFaultAndCountsZero(t *testing.T) {
	t.Parallel()
	boom := errors.New("policy unreadable")
	got, _, _ := countWith(t, func() (string, error) { return "", boom }, measuredPool(1, 3, nil), measuredPool(2, 3, nil))
	if len(got.Clean) != 0 || !errors.Is(got.Fault, boom) || !errors.Is(got.Fault, ErrDeciderVersion) {
		t.Fatalf("count = %+v", got)
	}
	msg := (&RolloutError{Need: RolloutNeed, Fault: got.Fault}).Error()
	if !strings.Contains(msg, "decider version is unreadable") || strings.Contains(msg, "evidence chain is unreadable") {
		t.Fatalf("the version fault carries the wrong label: %q", msg)
	}
	broken := (&RolloutError{Need: RolloutNeed, Fault: errors.New("ledger")}).Error()
	if !strings.Contains(broken, "evidence chain is unreadable") {
		t.Fatalf("a chain fault lost its label: %q", broken)
	}
}

func TestAT13_ANilVersionPortIsAFaultWhenAPoolHoldsAVerify(t *testing.T) {
	t.Parallel()
	got, _, _ := countWith(t, nil, measuredPool(1, 3, nil))
	if got.Fault == nil || !errors.Is(got.Fault, ErrDeciderVersion) {
		t.Fatalf("fault = %v", got.Fault)
	}
}

func TestAT13_TheVersionIsReadOnceAndOnlyWhenAPoolHoldsAVerify(t *testing.T) {
	t.Parallel()
	calls := 0
	counted := func() (string, error) { calls++; return versionV, nil }
	countWith(t, counted, cleanRecord(1), cleanRecord(2))
	if calls != 0 {
		t.Fatalf("the version was read %d times for pools with no verify", calls)
	}
	countWith(t, counted, measuredPool(1, 2, nil), measuredPool(2, 2, nil), measuredPool(3, 2, nil))
	if calls != 1 {
		t.Fatalf("the version was read %d times, want 1", calls)
	}
}

func TestAT13_AQueueWithNoVerifyNeverReadsTheVersionAndTheGateExcludesThePoolAsNotMeasured(t *testing.T) {
	t.Parallel()
	calls := 0
	failing := func() (string, error) { calls++; return "", errors.New("policy unreadable") }
	emptyQueue := func(pool int) WaveRecord {
		rec := cleanRecord(pool)
		rec.Queue = &landqueue.State{}
		return rec
	}
	got, _, _ := countWith(t, failing, emptyQueue(1), emptyQueue(2))
	if calls != 0 {
		t.Fatalf("the version was read %d times for queues with no verify", calls)
	}
	if got.Fault != nil || len(got.Clean) != 0 {
		t.Fatalf("count = %+v", got)
	}
	for _, pool := range []int{1, 2} {
		if !strings.Contains(got.Excluded[pool], "not measured") {
			t.Errorf("pool %d excluded as %q", pool, got.Excluded[pool])
		}
	}
}

func TestAT13_ANewerPoolWithNoDecidedMemberOrNoEvidenceIsSkippedAndTheOlderPoolCounts(t *testing.T) {
	t.Parallel()
	noEvidence := measuredPool(2, 3, func(r *WaveRecord) { r.Members = map[int]MemberState{3: {Status: MemberFailed}}; r.Queue = nil })
	for name, newer := range map[string]WaveRecord{"n = 0": cleanRecord(2), "no evidence": noEvidence} {
		got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 3, nil), newer)
		if !slices.Equal(got.Clean, []int{1}) {
			t.Errorf("%s: clean = %v, want [1]", name, got.Clean)
		}
		if _, listed := got.Excluded[2]; !listed {
			t.Errorf("%s: the skipped pool has no reason", name)
		}
	}
}

func TestAT13_ANewerEndedPoolThatIsNotCleanStopsTheWalk(t *testing.T) {
	t.Parallel()
	notClean := measuredPool(2, 3, func(r *WaveRecord) { r.Failures = []DriverFailure{{Step: "flush", Error: "x"}} })
	got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 3, nil), notClean)
	if len(got.Clean) != 0 {
		t.Fatalf("clean = %v, want none", got.Clean)
	}
	if want := "behind pool 2, which stops the walk"; got.Excluded[1] != want {
		t.Fatalf("pool 1 reason = %q, want %q", got.Excluded[1], want)
	}
	if !strings.Contains(got.Excluded[2], "driver failure at flush") {
		t.Fatalf("pool 2 reason = %q", got.Excluded[2])
	}
}

func TestAT13_APoolThatNeverEndedStopsTheWalk(t *testing.T) {
	t.Parallel()
	crashed := measuredPool(2, 3, func(r *WaveRecord) { r.Ended = false })
	got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 3, nil), crashed)
	if len(got.Clean) != 0 || !strings.Contains(got.Excluded[2], "has no Ended") || !strings.Contains(got.Excluded[1], "behind pool 2") {
		t.Fatalf("count = %+v", got)
	}
}

func TestAT13_TwoMeasuredPoolsWithNoScoreCountTwoAndTheBarRefusesWithTheNamedReasons(t *testing.T) {
	t.Parallel()
	got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 10, nil), measuredPool(2, 10, nil))
	if !slices.Equal(got.Clean, []int{1, 2}) || got.Fault != nil {
		t.Fatalf("count = %+v, want 2/2", got)
	}
	r := gatedEnforceRig(5)
	r.d.Clean = func() Readiness { return got }
	var refusal *RolloutError
	if err := r.d.Check(); !errors.As(err, &refusal) {
		t.Fatalf("Check = %v, want a RolloutError: enforce was admitted with no scored member and no pinned mode", err)
	}
	if !slices.Equal(refusal.Clean, []int{1, 2}) {
		t.Errorf("the refusal counts %v, want 2/2", refusal.Clean)
	}
	reasons := map[string]string{}
	for _, item := range refusal.Bar {
		reasons[item.Name] = item.Reason
	}
	if reasons[BarScores] != "no scored member" || reasons[BarMode] != "no pinned merge mode" || len(reasons) != 2 {
		t.Errorf("the refusal names the bar items %v, want the scores and the mode only", reasons)
	}
	if item := barItem(t, got, BarSample); !item.Pass {
		t.Errorf("a sample of n=20 refused: %+v", item)
	}
}

func TestAT13_TheSampleNeedsTwentyDecidedMembers(t *testing.T) {
	t.Parallel()
	got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 5, nil), measuredPool(2, 5, nil))
	item := barItem(t, got, BarSample)
	if item.Pass || item.Reason != "sample n=10 below 20" {
		t.Fatalf("sample item = %+v", item)
	}
}

func TestBarConstants_TheSampleIsTwentyAndTheFlakeShareIsOneFifth(t *testing.T) {
	t.Parallel()
	if SampleNeed != 20 || MaxFlakeShare != 0.2 {
		t.Fatalf("sample %d, flake share %v; the spec fixes 20 and 0.2", SampleNeed, MaxFlakeShare)
	}
}

func TestFaultLine_LabelsAVersionFaultApartFromAChainFault(t *testing.T) {
	t.Parallel()
	version := fmt.Errorf("%w: %w", ErrDeciderVersion, errors.New("no policy"))
	if got := FaultLine(version); got != "the decider version is unreadable: no policy" {
		t.Errorf("version fault = %q", got)
	}
	if got := FaultLine(errors.New("ledger")); got != "the evidence chain is unreadable: ledger" {
		t.Errorf("chain fault = %q", got)
	}
}

func TestAT13_TheWalkKeepsCollectingPoolsUntilTheSampleHoldsTwenty(t *testing.T) {
	t.Parallel()
	got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 8, nil), measuredPool(2, 8, nil), measuredPool(3, 8, nil), measuredPool(4, 8, nil))
	if !slices.Equal(got.Clean, []int{2, 3, 4}) {
		t.Fatalf("clean = %v, want [2 3 4]: the three newest pools hold 24 members", got.Clean)
	}
	if _, listed := got.Excluded[1]; listed {
		t.Error("a pool that the sample did not need is listed as excluded")
	}
	small, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 2, nil), measuredPool(2, 2, nil), measuredPool(3, 2, nil))
	if !slices.Equal(small.Clean, []int{1, 2, 3}) {
		t.Fatalf("clean = %v, want all three pools when n stays below 20", small.Clean)
	}
}

func scoredPool(pool int, score string) WaveRecord {
	return measuredPool(pool, 10, func(r *WaveRecord) {
		for c, m := range r.Members {
			m.Score = score
			r.Members[c] = m
		}
	})
}

func TestAT13_TheScoreItemNeedsAScoredMemberAndNoFalseEjectionOrEscape(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		score  string
		pass   bool
		reason string
	}{
		"all correct":    {landqueue.ScoreCorrect, true, ""},
		"unscored":       {landqueue.ScoreUnscored, false, "no scored member"},
		"false ejection": {landqueue.ScoreFalseEjection, false, "false ejections 20, escapes 0"},
		"escape":         {landqueue.ScoreEscape, false, "false ejections 0, escapes 20"},
	} {
		got, _, _ := countWith(t, atVersion(versionV), scoredPool(1, tc.score), scoredPool(2, tc.score))
		item := barItem(t, got, BarScores)
		if item.Pass != tc.pass || item.Reason != tc.reason {
			t.Errorf("%s: scores item = %+v", name, item)
		}
	}
}

func flakyPool(pool, flaky, steady int) WaveRecord {
	return measuredPool(pool, 10, func(r *WaveRecord) {
		var vs []landqueue.Verify
		for i := 0; i < flaky; i++ {
			tree := "flaky-" + strconv.Itoa(pool) + "-" + strconv.Itoa(i)
			red := ranVerify("r"+tree, tree, landqueue.OutcomeRed, 0, 1)
			green := ranVerify("g"+tree, tree, landqueue.OutcomeGreen, 2, 3)
			vs = append(vs, red, green)
		}
		for i := 0; i < steady; i++ {
			tree := "steady-" + strconv.Itoa(pool) + "-" + strconv.Itoa(i)
			vs = append(vs, ranVerify("s"+tree, tree, landqueue.OutcomeGreen, 0, 1))
		}
		r.Queue.Verifies = append(r.Queue.Verifies, vs...)
	})
}

func TestAT13_TheFlakeItemIsUnmeasuredWithNoTreeAndFailsAboveOneFifth(t *testing.T) {
	t.Parallel()
	none := measuredPool(1, 10, func(r *WaveRecord) { r.Queue.Verifies[0].Tree = "" })
	got, _, _ := countWith(t, atVersion(versionV), none)
	if item := barItem(t, got, BarFlakes); item.Pass || item.Reason != "flake share unmeasured" {
		t.Errorf("no tree: %+v", item)
	}
	got, _, _ = countWith(t, atVersion(versionV), flakyPool(1, 1, 4), flakyPool(2, 0, 0))
	if item := barItem(t, got, BarFlakes); !item.Pass {
		t.Errorf("1 flaky tree in 6 (0.17) refused: %+v", item)
	}
	got, _, _ = countWith(t, atVersion(versionV), flakyPool(1, 1, 2), flakyPool(2, 0, 0))
	if item := barItem(t, got, BarFlakes); !item.Pass {
		t.Errorf("1 flaky tree in 5 (exactly 0.2) refused: %+v", item)
	}
	got, _, _ = countWith(t, atVersion(versionV), flakyPool(1, 2, 3), flakyPool(2, 0, 0))
	if item := barItem(t, got, BarFlakes); item.Pass || item.Reason != "flake share above 0.2" {
		t.Errorf("2 flaky trees in 6 (0.33) passed: %+v", item)
	}
}

func TestAT13_TheModeItemAlwaysRefusesUntilTheKeyExists(t *testing.T) {
	t.Parallel()
	got, _, _ := countWith(t, atVersion(versionV), scoredPool(1, landqueue.ScoreCorrect), scoredPool(2, landqueue.ScoreCorrect))
	if item := barItem(t, got, BarMode); item.Pass || item.Reason != "no pinned merge mode" {
		t.Fatalf("mode item = %+v", item)
	}
}

func TestAT13_AdmissionReadsTheCleanPoolsTheFaultAndEachNamedBarItem(t *testing.T) {
	t.Parallel()
	drop := func(name string) Readiness {
		ready := admitting(1, 2)
		ready.Bar = slices.DeleteFunc(slices.Clone(ready.Bar), func(b BarItem) bool { return b.Name == name })
		return ready
	}
	fail := func(name string) Readiness {
		ready := admitting(1, 2)
		ready.Bar = slices.Clone(ready.Bar)
		for i := range ready.Bar {
			if ready.Bar[i].Name == name {
				ready.Bar[i].Pass = false
			}
		}
		return ready
	}
	faulted := admitting(1, 2)
	faulted.Fault = errors.New("chain")
	for name, tc := range map[string]struct {
		ready   Readiness
		admits  bool
		refusal string
	}{
		"every part holds":      {admitting(1, 2), true, ""},
		"one clean pool":        {admitting(1), false, ""},
		"a fault":               {faulted, false, ""},
		"sample fails":          {fail(BarSample), false, BarSample},
		"scores fail":           {fail(BarScores), false, BarScores},
		"flakes fail":           {fail(BarFlakes), false, BarFlakes},
		"mode fails":            {fail(BarMode), false, BarMode},
		"mode item is missing":  {drop(BarMode), false, BarMode},
		"no bar item evaluated": {Readiness{Clean: []int{1, 2}}, false, BarSample},
	} {
		if got := tc.ready.Admits(); got != tc.admits {
			t.Errorf("%s: Admits = %v, want %v", name, got, tc.admits)
		}
		if tc.refusal != "" {
			refused := tc.ready.Refusals()
			if !slices.ContainsFunc(refused, func(b BarItem) bool { return b.Name == tc.refusal }) {
				t.Errorf("%s: refusals %+v lack %q", name, refused, tc.refusal)
			}
		}
	}
	if len(admitting(1, 2).Refusals()) != 0 {
		t.Error("a passing bar names a refusal")
	}
}

func TestAT13_TheRefusalNamesEachFailedBarItemWithItsReason(t *testing.T) {
	t.Parallel()
	ready := admitting(1, 2)
	ready.Bar[1] = BarItem{Name: BarScores, Reason: "no scored member"}
	msg := (&RolloutError{Clean: ready.Clean, Need: RolloutNeed, Bar: ready.Refusals()}).Error()
	if !strings.Contains(msg, "bar item scores refuses: no scored member") {
		t.Fatalf("message = %q", msg)
	}
}

func TestAT13_AnEnforcePoolStaysUnlistedAndTheWalkSkipsIt(t *testing.T) {
	t.Parallel()
	enforced := measuredPool(2, 3, func(r *WaveRecord) { r.Stage = policy.FleetIntegrationEnforce })
	got, _, _ := countWith(t, atVersion(versionV), measuredPool(1, 3, nil), enforced)
	if _, listed := got.Excluded[2]; listed || !slices.Equal(got.Clean, []int{1}) {
		t.Fatalf("count = %+v", got)
	}
}
