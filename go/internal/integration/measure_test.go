package integration

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration/landqueue"
)

const versionV = "v1"

var measureAt = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func ranVerify(id, tree, outcome string, startMin, endMin int, members ...int) landqueue.Verify {
	return landqueue.Verify{
		ID: id, Role: landqueue.RoleMain, Tree: tree, Members: members, DeciderVersion: versionV, Outcome: outcome,
		OpenedAt:  measureAt,
		StartedAt: measureAt.Add(time.Duration(startMin) * time.Minute),
		EndedAt:   measureAt.Add(time.Duration(endMin) * time.Minute),
	}
}

func measuredRecord(pool int, queue landqueue.State, members map[int]MemberState) WaveRecord {
	rec := cleanRecord(pool)
	rec.Members = members
	rec.Queue = &queue
	return rec
}

func TestPoolMeasure_APoolWithNoVerifyIsNullAndNeverZero(t *testing.T) {
	t.Parallel()
	m := PoolMeasureOf(cleanRecord(1), versionV)
	if m.Decided != 0 || m.PInt() != nil || m.Flake() != nil || m.RunsPerLanded() != nil {
		t.Fatalf("measure = %+v, p_int %v", m, m.PInt())
	}
	if len(m.T) != 0 {
		t.Fatalf("T = %v, want none", m.T)
	}
}

func TestPoolMeasure_TwentyDecidedWithFiveEjectedGivesPIntOneQuarter(t *testing.T) {
	t.Parallel()
	members := map[int]MemberState{}
	var promoted, ejectedMembers []int
	var ejections []landqueue.Ejection
	for c := 1; c <= 20; c++ {
		members[c] = MemberState{Status: MemberMerged}
		if c <= 5 {
			ejectedMembers = append(ejectedMembers, c)
			ejections = append(ejections, landqueue.Ejection{Member: c, Verify: "bad"})
		} else {
			promoted = append(promoted, c)
		}
	}
	good := ranVerify("good", "t1", landqueue.OutcomeGreen, 0, 10, promoted...)
	good.Promoted = true
	bad := ranVerify("bad", "t2", landqueue.OutcomeRed, 0, 20, ejectedMembers...)
	rec := measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{good, bad}, Ejections: ejections}, members)

	m := PoolMeasureOf(rec, versionV)

	if m.Decided != 20 || m.Ejected != 5 {
		t.Fatalf("decided %d ejected %d, want 20 and 5", m.Decided, m.Ejected)
	}
	if p := m.PInt(); p == nil || *p != 0.25 {
		t.Fatalf("p_int = %v, want 0.25", p)
	}
	if l := m.RunsPerLanded(); l == nil || *l != 2.0/15.0 {
		t.Fatalf("verifies per landed change = %v, want 2/15", l)
	}
}

func TestPoolMeasure_AMemberEjectedByTwoVerifiesCountsOnce(t *testing.T) {
	t.Parallel()
	bad := ranVerify("bad", "t1", landqueue.OutcomeRed, 0, 5, 2)
	again := ranVerify("bad-v2", "t2", landqueue.OutcomeRed, 6, 9, 2)
	rec := measuredRecord(1, landqueue.State{
		Verifies:  []landqueue.Verify{bad, again},
		Ejections: []landqueue.Ejection{{Member: 2, Verify: "bad"}, {Member: 2, Verify: "bad-v2"}},
	}, map[int]MemberState{2: {Status: MemberEjected}})
	m := PoolMeasureOf(rec, versionV)
	if m.Decided != 1 || m.Ejected != 1 {
		t.Fatalf("decided %d ejected %d, want 1 and 1", m.Decided, m.Ejected)
	}
}

func TestMeasureOf_IsTheOneHomeOfMeasuringAPoolUnderAVersionPort(t *testing.T) {
	t.Parallel()
	v := ranVerify("b1", "t1", landqueue.OutcomeGreen, 0, 5, 2)
	v.Promoted = true
	rec := measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{v}}, map[int]MemberState{2: {Status: MemberMerged}})
	calls := 0
	port := func() (string, error) { calls++; return versionV, nil }
	if m, err := MeasureOf(rec, port); err != nil || m.Decided != 1 || calls != 1 {
		t.Fatalf("measure %+v err %v calls %d, want 1 decided and 1 call", m, err, calls)
	}
	if m, err := MeasureOf(cleanRecord(2), port); err != nil || m.Decided != 0 || calls != 1 {
		t.Fatalf("a pool with no verify read the port: %+v %v calls %d", m, err, calls)
	}
	if _, err := MeasureOf(rec, nil); !errors.Is(err, ErrDeciderVersion) {
		t.Fatalf("a nil port = %v, want ErrDeciderVersion", err)
	}
	broken := errors.New("policy gone")
	if _, err := MeasureOf(rec, func() (string, error) { return "", broken }); !errors.Is(err, ErrDeciderVersion) || !errors.Is(err, broken) {
		t.Fatalf("a port error = %v, want ErrDeciderVersion wrapping it", err)
	}
}

func TestPoolMeasure_AVerifyOfAnotherVersionCountsForNothing(t *testing.T) {
	t.Parallel()
	v := ranVerify("b1", "t1", landqueue.OutcomeGreen, 0, 5, 2)
	v.Promoted, v.DeciderVersion = true, "old"
	other := ranVerify("b2", "t2", landqueue.OutcomeRed, 0, 5, 3)
	other.DeciderVersion = ""
	rec := measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{v, other}, Ejections: []landqueue.Ejection{{Member: 3, Verify: "b2"}}},
		map[int]MemberState{2: {Status: MemberMerged}, 3: {Status: MemberEjected}})
	m := PoolMeasureOf(rec, versionV)
	if m.Decided != 0 || m.Ejected != 0 || len(m.T) != 0 || m.Trees != 0 {
		t.Fatalf("measure = %+v, want nothing counted", m)
	}
}

func TestPoolMeasure_TAndWaitArePercentilesOfTheRunTimes(t *testing.T) {
	t.Parallel()
	var vs []landqueue.Verify
	for i := 1; i <= 10; i++ {
		v := ranVerify("b"+strconv.Itoa(i), "t"+strconv.Itoa(i), landqueue.OutcomeGreen, i, i+i*10, 2)
		vs = append(vs, v)
	}
	open := ranVerify("open", "to", landqueue.OutcomeOpen, 0, 99, 2)
	hostFail := ranVerify("hf", "th", landqueue.OutcomeHostFailure, 0, 99, 2)
	vs = append(vs, open, hostFail)
	m := PoolMeasureOf(measuredRecord(1, landqueue.State{Verifies: vs}, map[int]MemberState{2: {Status: MemberComposed}}), versionV)

	if got, want := Percentile(m.T, 50), 50*time.Minute; got != want {
		t.Errorf("T p50 = %v, want %v", got, want)
	}
	if got, want := Percentile(m.T, 90), 90*time.Minute; got != want {
		t.Errorf("T p90 = %v, want %v", got, want)
	}
	if got, want := Percentile(m.Wait, 50), 5*time.Minute; got != want {
		t.Errorf("wait p50 = %v, want %v", got, want)
	}
	if got := Percentile(nil, 50); got != 0 {
		t.Errorf("percentile of none = %v, want 0", got)
	}
}

func TestPoolMeasure_AFlakeIsATreeWithARedRunAndALaterGreenRun(t *testing.T) {
	t.Parallel()
	red := ranVerify("b1", "tree-a", landqueue.OutcomeRed, 0, 5, 2)
	green := ranVerify("b1-v2", "tree-a", landqueue.OutcomeGreen, 6, 9, 2)
	greenFirst := ranVerify("b2", "tree-b", landqueue.OutcomeGreen, 0, 5, 3)
	redLater := ranVerify("b2-v2", "tree-b", landqueue.OutcomeRed, 6, 9, 3)
	steady := ranVerify("b3", "tree-c", landqueue.OutcomeGreen, 0, 5, 4)
	m := PoolMeasureOf(measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{red, green, greenFirst, redLater, steady}},
		map[int]MemberState{2: {Status: MemberComposed}, 3: {Status: MemberComposed}, 4: {Status: MemberComposed}}), versionV)
	if m.Trees != 3 || m.FlakyTrees != 1 {
		t.Fatalf("trees %d flaky %d, want 3 and 1", m.Trees, m.FlakyTrees)
	}
	if f := m.Flake(); f == nil || *f != 1.0/3.0 {
		t.Fatalf("flake share = %v, want 1/3", f)
	}
}

func TestPercentile_RanksDurationsThatArriveOutOfOrderAndLeavesTheCallerSliceAlone(t *testing.T) {
	t.Parallel()
	in := []time.Duration{90 * time.Minute, 10 * time.Minute, 50 * time.Minute, 20 * time.Minute, 40 * time.Minute}
	if got, want := Percentile(in, 50), 40*time.Minute; got != want {
		t.Fatalf("p50 = %v, want %v", got, want)
	}
	if got, want := Percentile(in, 90), 90*time.Minute; got != want {
		t.Fatalf("p90 = %v, want %v", got, want)
	}
	if in[0] != 90*time.Minute || in[1] != 10*time.Minute {
		t.Fatalf("Percentile changed the caller slice: %v", in)
	}
}

func TestPoolMeasure_ARedThenAGreenThenALaterRedIsStillAFlake(t *testing.T) {
	t.Parallel()
	red := ranVerify("b1", "tree-a", landqueue.OutcomeRed, 0, 5, 2)
	green := ranVerify("b1-v2", "tree-a", landqueue.OutcomeGreen, 6, 9, 2)
	redAgain := ranVerify("b1-v3", "tree-a", landqueue.OutcomeRed, 10, 14, 2)
	m := PoolMeasureOf(measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{red, green, redAgain}},
		map[int]MemberState{2: {Status: MemberComposed}}), versionV)
	if m.Trees != 1 || m.FlakyTrees != 1 {
		t.Fatalf("trees %d flaky %d, want 1 and 1", m.Trees, m.FlakyTrees)
	}
}

func TestPoolMeasure_ARedAndAGreenThatEndTogetherAreNotAFlake(t *testing.T) {
	t.Parallel()
	red := ranVerify("b1", "tree-a", landqueue.OutcomeRed, 0, 5, 2)
	green := ranVerify("b1-v2", "tree-a", landqueue.OutcomeGreen, 1, 5, 2)
	m := PoolMeasureOf(measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{red, green}},
		map[int]MemberState{2: {Status: MemberComposed}}), versionV)
	if m.Trees != 1 || m.FlakyTrees != 0 {
		t.Fatalf("trees %d flaky %d, want 1 and 0", m.Trees, m.FlakyTrees)
	}
}

func TestPoolMeasure_ScoresCountOnlyDecidedMembers(t *testing.T) {
	t.Parallel()
	v := ranVerify("b1", "t1", landqueue.OutcomeGreen, 0, 5, 1, 2, 3, 4)
	v.Promoted = true
	rec := measuredRecord(1, landqueue.State{Verifies: []landqueue.Verify{v}}, map[int]MemberState{
		1: {Status: MemberMerged, Score: landqueue.ScoreCorrect},
		2: {Status: MemberMerged, Score: landqueue.ScoreFalseEjection},
		3: {Status: MemberMerged, Score: landqueue.ScoreEscape},
		4: {Status: MemberMerged, Score: landqueue.ScoreUnscored},
		5: {Status: MemberMerged, Score: landqueue.ScoreEscape},
	})
	m := PoolMeasureOf(rec, versionV)
	if m.Scored != 3 || m.FalseEjections != 1 || m.Escapes != 1 || m.Unscored != 1 {
		t.Fatalf("scores = %+v, want 3 scored, 1 false ejection, 1 escape, 1 unscored", m)
	}
}

func TestSumMeasures_AddsTheCountsAndKeepsTheSharesHonest(t *testing.T) {
	t.Parallel()
	a := PoolMeasure{Decided: 5, Ejected: 1, Trees: 4, FlakyTrees: 1, Scored: 2, Escapes: 1}
	b := PoolMeasure{Decided: 15, Ejected: 4, Trees: 6, FlakyTrees: 1, Scored: 3, FalseEjections: 1, Unscored: 2, Promoted: 11, Verifies: 7}
	sum := SumMeasures([]PoolMeasure{a, b})
	if sum.Decided != 20 || sum.Ejected != 5 || sum.Trees != 10 || sum.FlakyTrees != 2 || sum.Scored != 5 || sum.Escapes != 1 || sum.FalseEjections != 1 || sum.Unscored != 2 {
		t.Fatalf("sum = %+v", sum)
	}
	if p := sum.PInt(); p == nil || *p != 0.25 {
		t.Fatalf("p_int = %v", p)
	}
	if got := SumMeasures(nil); got.PInt() != nil {
		t.Fatal("the sum of no pool has a p_int")
	}
}

func TestMeasureLine_NamesNAndPIntOrNone(t *testing.T) {
	t.Parallel()
	if got := MeasureLine(PoolMeasure{}); got != "measure: n=0, p_int none, flake share none, no run" {
		t.Errorf("empty line = %q", got)
	}
	m := PoolMeasure{Decided: 20, Ejected: 5, Trees: 4, FlakyTrees: 1, Promoted: 15, Verifies: 3,
		T: []time.Duration{time.Minute, 3 * time.Minute}, Wait: []time.Duration{2 * time.Minute, 4 * time.Minute}}
	if got := MeasureLine(m); got != "measure: n=20, p_int 0.25, flake share 0.25, T p50 1m0s p90 3m0s, wait p50 2m0s p90 4m0s, runs per landed 0.20" {
		t.Errorf("line = %q", got)
	}
}
