package layerreport

import (
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/critpath"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

var epoch = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

func tm(m float64) time.Time { return epoch.Add(time.Duration(m * float64(time.Minute))) }

func dur(m float64) time.Duration { return time.Duration(m * float64(time.Minute)) }

func todaysCycle(id int) lanetime.Cycle {
	return lanetime.Cycle{
		ID: id,
		Spans: []lanetime.Span{
			{Phase: "scout", Start: tm(0), End: tm(10), Verdict: "PASS"},
			{Phase: "build", Start: tm(10), End: tm(40), Verdict: "PASS"},
		},
		Calls:     []lanetime.Call{{Phase: "build", CLI: "claude-tmux", Start: tm(15), End: tm(25)}},
		LockWaits: []lanetime.LockWait{{At: tm(35), Wait: dur(5)}},
	}
}

func spanByID(t *testing.T, tree Tree, id string) critpath.Span {
	t.Helper()
	for _, s := range tree.Spans {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("span %s is not in the tree %v", id, tree.Spans)
	return critpath.Span{}
}

func TestSpanAdapter_MapsTodaysRecordsToSpans(t *testing.T) {
	t.Parallel()
	tree := TreeOf(todaysCycle(7))
	if tree.Root != "cycle-7" || len(tree.Spans) != 5 {
		t.Fatalf("root %q with %d spans, want cycle-7 with 5 (root, 2 phases, 1 call, 1 lock wait)", tree.Root, len(tree.Spans))
	}
	want := map[string]struct {
		parent     string
		start, end time.Time
		segment    Segment
	}{
		"cycle-7":                {"", tm(0), tm(40), Segment{"L3", "lane"}},
		"cycle-7.scout.0":        {"cycle-7", tm(0), tm(10), Segment{"L2", "scout"}},
		"cycle-7.build.1":        {"cycle-7", tm(10), tm(40), Segment{"L2", "build"}},
		"cycle-7.build.1.call.0": {"cycle-7.build.1", tm(15), tm(25), Segment{"L0", "build call"}},
		"cycle-7.build.1.lock.0": {"cycle-7.build.1", tm(30), tm(35), Segment{"L0", "build lock wait"}},
	}
	for id, w := range want {
		got := spanByID(t, tree, id)
		if got.Parent != w.parent || !got.Start.Equal(w.start) || !got.End.Equal(w.end) || got.Async {
			t.Errorf("%s = %+v, want parent %q %v..%v sync", id, got, w.parent, w.start, w.end)
		}
		if tree.Segments[id] != w.segment {
			t.Errorf("%s segment = %+v, want %+v", id, tree.Segments[id], w.segment)
		}
	}
}

func TestSpanAdapter_ACallBelongsToThePhaseThatHoldsItsStart(t *testing.T) {
	t.Parallel()
	c := todaysCycle(7)
	c.Calls = append(c.Calls,
		lanetime.Call{Phase: "audit", Start: tm(16), End: tm(20)},
		lanetime.Call{Phase: "build", Start: tm(45), End: tm(50)},
		lanetime.Call{Phase: "build", Start: tm(26), End: tm(26)},
	)
	tree := TreeOf(c)
	if len(tree.Spans) != 5 {
		t.Errorf("%d spans, want 5: a call of another phase, outside the span or with no length is not mapped", len(tree.Spans))
	}
}

func TestSpanAdapter_ALockWaitBelongsToThePhaseThatHoldsItsStamp(t *testing.T) {
	t.Parallel()
	c := todaysCycle(7)
	c.LockWaits = []lanetime.LockWait{{At: tm(5), Wait: dur(2)}, {At: tm(50), Wait: dur(2)}, {At: tm(20), Wait: 0}}
	tree := TreeOf(c)
	lock := spanByID(t, tree, "cycle-7.scout.0.lock.0")
	if lock.Parent != "cycle-7.scout.0" || !lock.Start.Equal(tm(3)) || !lock.End.Equal(tm(5)) {
		t.Errorf("lock span = %+v, want scout, 09:03 to 09:05", lock)
	}
	if len(tree.Spans) != 5 {
		t.Errorf("%d spans, want 5: a stamp outside every phase and a wait of 0 are not mapped", len(tree.Spans))
	}
}

func TestSpanAdapter_ARecordOnASharedPhaseEdgeLandsInTheSpanTheCycleRuleNames(t *testing.T) {
	t.Parallel()
	c := lanetime.Cycle{
		ID: 1,
		Spans: []lanetime.Span{
			{Phase: "build", Start: tm(10), End: tm(20)},
			{Phase: "build", Start: tm(20), End: tm(30)},
		},
		Calls:     []lanetime.Call{{Phase: "build", Start: tm(20), End: tm(22)}},
		LockWaits: []lanetime.LockWait{{At: tm(20), Wait: dur(1)}},
	}
	tree := TreeOf(c)
	call := spanByID(t, tree, "cycle-1.build.1.call.0")
	lock := spanByID(t, tree, "cycle-1.build.0.lock.0")
	if call.Parent != "cycle-1.build.1" || lock.Parent != "cycle-1.build.0" {
		t.Errorf("call parent %q, lock parent %q, want the later span 1 for the call and the earlier span 0 for the lock wait", call.Parent, lock.Parent)
	}
	path, err := PathOf(c)
	if err != nil {
		t.Fatalf("PathOf: %v", err)
	}
	var callOnPath bool
	for _, n := range path {
		callOnPath = callOnPath || n.Segment == (Segment{"L0", "build call"})
	}
	if !callOnPath {
		t.Errorf("path %+v has no build call: a call on the edge was dropped from the layered report", path)
	}
}

func TestSpanAdapter_TheRootCoversThePhasesInAnyOrderOfTheRecords(t *testing.T) {
	t.Parallel()
	c := todaysCycle(7)
	c.Spans[0], c.Spans[1] = c.Spans[1], c.Spans[0]
	root := spanByID(t, TreeOf(c), "cycle-7")
	if !root.Start.Equal(tm(0)) || !root.End.Equal(tm(40)) {
		t.Errorf("root = %v..%v, want 09:00..09:40", root.Start, root.End)
	}
}

func TestSpanAdapter_ACycleWithNoSpanHasNoTree(t *testing.T) {
	t.Parallel()
	tree := TreeOf(lanetime.Cycle{ID: 3})
	if tree.Root != "" || len(tree.Spans) != 0 {
		t.Errorf("tree = %+v, want empty", tree)
	}
	path, err := PathOf(lanetime.Cycle{ID: 3})
	if err != nil || path != nil {
		t.Errorf("path = %v, %v, want none", path, err)
	}
}

func TestPathOf_WalksTheCriticalPathOfOneCycle(t *testing.T) {
	t.Parallel()
	path, err := PathOf(todaysCycle(7))
	if err != nil {
		t.Fatal(err)
	}
	want := []OnPath{
		{Segment{"L3", "lane"}, dur(40), 0},
		{Segment{"L2", "build"}, dur(30), dur(15)},
		{Segment{"L0", "build lock wait"}, dur(5), dur(5)},
		{Segment{"L0", "build call"}, dur(10), dur(10)},
		{Segment{"L2", "scout"}, dur(10), dur(10)},
	}
	if !reflect.DeepEqual(path, want) {
		t.Errorf("path = %+v, want %+v", path, want)
	}
}

func TestPathOf_ASpanThatEndsBeforeItStartsIsAnError(t *testing.T) {
	t.Parallel()
	c := todaysCycle(7)
	c.Spans[0].End = tm(-5)
	if _, err := PathOf(c); err == nil {
		t.Error("want an error for a span that ends before it starts")
	}
}

func TestCollect_KeepsOneValuePerCycleForEachSegmentOnThePath(t *testing.T) {
	t.Parallel()
	second := todaysCycle(8)
	second.Spans = append(second.Spans, lanetime.Span{Phase: "build", Start: tm(40), End: tm(50), Verdict: "PASS"})
	got := Collect([]lanetime.Cycle{todaysCycle(7), second})
	if got.Cycles != 2 || !reflect.DeepEqual(got.Lane, []float64{2400, 3000}) {
		t.Errorf("cycles %d lane %v, want 2 and [2400 3000]", got.Cycles, got.Lane)
	}
	if build := got.Series("L2", "build"); !reflect.DeepEqual(build, []float64{1800, 2400}) {
		t.Errorf("build = %v, want the wall of every build span of a cycle summed: [1800 2400]", build)
	}
	if lock := got.Series("L0", "build lock wait"); !reflect.DeepEqual(lock, []float64{300, 300}) {
		t.Errorf("lock wait = %v, want [300 300]", lock)
	}
	if lane := got.Series("L3", "lane"); !reflect.DeepEqual(lane, got.Lane) {
		t.Errorf("lane series = %v, want the lane values", lane)
	}
	if none := got.Series("L0", "ship call"); len(none) != 0 {
		t.Errorf("series of an absent segment = %v, want none", none)
	}
	if got.Residual["scout"] != (Residual{Self: dur(10) * 2, Wall: dur(10) * 2}) || got.Residual["build"].Self != dur(15)*2+dur(10) {
		t.Errorf("residual = %+v", got.Residual)
	}
}

func TestCollect_ASegmentOffThePathLeavesNoValue(t *testing.T) {
	t.Parallel()
	c := todaysCycle(7)
	c.Calls = []lanetime.Call{{Phase: "build", CLI: "claude-tmux", Start: tm(15), End: tm(35)}}
	c.LockWaits = []lanetime.LockWait{{At: tm(30), Wait: dur(5)}}
	got := Collect([]lanetime.Cycle{c})
	if lock := got.Series("L0", "build lock wait"); len(lock) != 0 {
		t.Errorf("lock wait = %v, want none: the call ends later, so the wait is off the path", lock)
	}
}

func TestCollect_ASkippedCycleIsNamedAndNotCounted(t *testing.T) {
	t.Parallel()
	bad := todaysCycle(9)
	bad.Spans[0].End = tm(-5)
	got := Collect([]lanetime.Cycle{todaysCycle(7), bad, {ID: 10}})
	if got.Cycles != 1 || !reflect.DeepEqual(got.Skipped, []int{9}) {
		t.Errorf("cycles %d skipped %v, want 1 and [9]", got.Cycles, got.Skipped)
	}
}

func collectedOf(builds ...float64) Collected {
	var cycles []lanetime.Cycle
	for i, secs := range builds {
		cycles = append(cycles, lanetime.Cycle{ID: i + 1, Spans: []lanetime.Span{{Phase: "build", Start: epoch, End: epoch.Add(time.Duration(secs * float64(time.Second)))}}})
	}
	return Collect(cycles)
}

func ramp(from float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = from + float64(i)
	}
	return out
}

func TestBuild_ARowComparesItsSegmentWithTheReference(t *testing.T) {
	t.Parallel()
	rep := Build(collectedOf(ramp(50, 10)...), collectedOf(ramp(100, 10)...), latverdict.DefaultNoiseFloor)
	if rep.Cycles != 10 || rep.RefCycles != 10 || len(rep.Rows) != 1 {
		t.Fatalf("report = %+v", rep)
	}
	row := rep.Rows[0]
	if row.Layer != "L2" || row.Segment != "build" || row.N != 10 || row.RefN != 10 || row.Rate != 1 {
		t.Errorf("row = %+v", row)
	}
	if row.P50 == nil || *row.P50 != 54.5 || row.RefP50 == nil || *row.RefP50 != 104.5 {
		t.Errorf("p50 %v ref %v, want 54.5 and 104.5", row.P50, row.RefP50)
	}
	if row.Verdict != latverdict.Different || row.DeltaPct > -47.8 || row.DeltaPct < -47.9 || row.P <= 0 || row.P > latverdict.DifferentP {
		t.Errorf("verdict %q delta %v%% p %v, want DIFFERENT, about -47.85 percent, p under 0.01", row.Verdict, row.DeltaPct, row.P)
	}
	if rep.Lane.Layer != "L3" || rep.Lane.Verdict != latverdict.Different {
		t.Errorf("lane = %+v", rep.Lane)
	}
}

func TestBuild_TheNoiseFloorIsTheCallersAndMovesTheVerdict(t *testing.T) {
	t.Parallel()
	in, ref := collectedOf(ramp(50, 10)...), collectedOf(ramp(100, 10)...)
	if got := Build(in, ref, 0.9).Rows[0].Verdict; got != latverdict.Same {
		t.Errorf("verdict under a floor of 0.9 = %q, want SAME", got)
	}
	if got := Build(in, ref, 0.01).Rows[0].Verdict; got != latverdict.Different {
		t.Errorf("verdict under a floor of 0.01 = %q, want DIFFERENT", got)
	}
}

func TestBuild_ASmallSampleHasNoPercentileAndNoVerdict(t *testing.T) {
	t.Parallel()
	rep := Build(collectedOf(ramp(50, 7)...), collectedOf(ramp(100, 10)...), latverdict.DefaultNoiseFloor)
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %+v, want 1", rep.Rows)
	}
	row := rep.Rows[0]
	if row.P50 != nil || row.Verdict != latverdict.NTooSmall || row.N != 7 {
		t.Errorf("row = %+v, want no p50 and n too small", row)
	}
	if row.RefP50 == nil {
		t.Errorf("the reference has 10 samples, so its p50 stays")
	}
}

func TestBuild_NoReferenceSaysSoAndKeepsTheOwnPercentile(t *testing.T) {
	t.Parallel()
	rep := Build(collectedOf(ramp(50, 10)...), Collected{}, latverdict.DefaultNoiseFloor)
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %+v, want 1", rep.Rows)
	}
	row := rep.Rows[0]
	if row.Verdict != latverdict.NoReference || row.RefP50 != nil || row.P50 == nil || row.RefN != 0 {
		t.Errorf("row = %+v", row)
	}
}

func TestBuild_AnEmptyWaveHasNoRowAndARateOfZero(t *testing.T) {
	t.Parallel()
	rep := Build(Collected{}, Collected{}, latverdict.DefaultNoiseFloor)
	if len(rep.Rows) != 0 || rep.Lane.Rate != 0 || rep.Lane.N != 0 || rep.Lane.Verdict != latverdict.NoReference {
		t.Errorf("report = %+v", rep)
	}
}

func TestBuild_TheRateIsTheShareOfCyclesThatHaveTheSegmentOnThePath(t *testing.T) {
	t.Parallel()
	with := todaysCycle(1)
	without := lanetime.Cycle{ID: 2, Spans: []lanetime.Span{{Phase: "scout", Start: tm(0), End: tm(10)}}}
	rep := Build(Collect([]lanetime.Cycle{with, without}), Collected{}, latverdict.DefaultNoiseFloor)
	for _, r := range rep.Rows {
		if r.Segment == "build" && r.Rate != 0.5 {
			t.Errorf("build rate = %v, want 0.5", r.Rate)
		}
		if r.Segment == "scout" && r.Rate != 1 {
			t.Errorf("scout rate = %v, want 1", r.Rate)
		}
	}
}

func TestBuild_RowsListTheMiddleLayerBeforeTheLowestAndTheLargestFirst(t *testing.T) {
	t.Parallel()
	rep := Build(Collect([]lanetime.Cycle{todaysCycle(1)}), Collected{}, latverdict.DefaultNoiseFloor)
	var order []string
	for _, r := range rep.Rows {
		order = append(order, r.Layer+" "+r.Segment)
	}
	want := []string{"L2 build", "L2 scout", "L0 build call", "L0 build lock wait"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
}

func TestBuild_TheResidualIsTheSelfShareOfEachPhase(t *testing.T) {
	t.Parallel()
	rep := Build(Collect([]lanetime.Cycle{todaysCycle(1)}), Collected{}, latverdict.DefaultNoiseFloor)
	want := []ResidualRow{{"build", 0.5}, {"scout", 1}}
	if !reflect.DeepEqual(rep.Residual, want) {
		t.Errorf("residual = %+v, want %+v", rep.Residual, want)
	}
}
