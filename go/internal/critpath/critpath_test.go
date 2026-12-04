package critpath

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"time"
)

const allowance = time.Millisecond

var epoch = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func at(sec float64) time.Time {
	return epoch.Add(time.Duration(sec * float64(time.Second)))
}

func sec(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func span(id, parent string, start, end float64) Span {
	return Span{ID: id, Parent: parent, Start: at(start), End: at(end)}
}

func asyncSpan(id, parent string, start, end float64) Span {
	s := span(id, parent, start, end)
	s.Async = true
	return s
}

func analyze(t *testing.T, spans []Span) Result {
	t.Helper()
	res, err := Analyze(spans, spans[0].ID, allowance)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return res
}

func pathIDs(res Result) []string {
	ids := make([]string, 0, len(res.Path))
	for _, n := range res.Path {
		ids = append(ids, n.ID)
	}
	return ids
}

func node(t *testing.T, res Result, id string) Node {
	t.Helper()
	for _, n := range res.Path {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("span %s is not on the path %v", id, pathIDs(res))
	return Node{}
}

func off(t *testing.T, res Result, id string) Off {
	t.Helper()
	for _, o := range res.Off {
		if o.ID == id {
			return o
		}
	}
	t.Fatalf("span %s is not off the path: %v", id, res.Off)
	return Off{}
}

func sumExclusive(res Result) time.Duration {
	var total time.Duration
	for _, n := range res.Path {
		total += n.Exclusive
	}
	return total
}

func fanOutSpans() []Span {
	return []Span{
		span("P", "", 0, 100),
		span("A", "P", 0, 30),
		span("B", "P", 30, 90),
		span("C", "P", 30, 60),
		asyncSpan("D", "P", 35, 100),
		span("E", "P", 5, 20),
	}
}

func TestCriticalPath_SerialChildrenAreAllOnThePath(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("S1", "P", 0, 30),
		span("S2", "P", 30, 60),
		span("S3", "P", 60, 100),
	})
	if got, want := pathIDs(res), []string{"P", "S3", "S2", "S1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if len(res.Off) != 0 {
		t.Errorf("off-path spans = %v, want none", res.Off)
	}
	if got := node(t, res, "P").Exclusive; got != 0 {
		t.Errorf("exclusive of P = %v, want 0", got)
	}
}

func TestCriticalPath_FanOutKeepsTheLastFinishingChild(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("X", "P", 0, 40),
		span("Y", "P", 0, 90),
		span("Z", "P", 0, 60),
	})
	if got, want := pathIDs(res), []string{"P", "Y"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if got := off(t, res, "Z"); got.SkippedBy != "Y" || got.Slack != sec(30) {
		t.Errorf("Z = %+v, want skipped by Y with slack 30s", got)
	}
	if got := off(t, res, "X"); got.SkippedBy != "Y" || got.Slack != sec(50) {
		t.Errorf("X = %+v, want skipped by Y with slack 50s", got)
	}
}

func TestCriticalPath_FanOutTieBreaksBySpanID(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 50),
		span("b", "P", 0, 50),
		span("a", "P", 0, 50),
	})
	if got, want := pathIDs(res), []string{"P", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
}

func TestCriticalPath_AsyncChildLeavesThePath(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("S", "P", 0, 50),
		asyncSpan("D", "P", 35, 100),
		span("Under", "D", 40, 90),
	})
	if got, want := pathIDs(res), []string{"P", "S"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(res.Async, []string{"D"}) {
		t.Errorf("async = %v, want [D]", res.Async)
	}
	if len(res.Off) != 0 {
		t.Errorf("an async child has no slack: %v", res.Off)
	}
	if got := node(t, res, "P").Exclusive; got != sec(50) {
		t.Errorf("exclusive of P = %v, want 50s", got)
	}
}

func TestCriticalPath_OverflowIsTruncatedAndCounted(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 10, 50),
		span("a", "P", 0, 30),
		span("b", "P", 40, 70),
		span("c", "P", 60, 80),
		span("d", "P", 0, 5),
	})
	if res.Truncated != 2 || res.Dropped != 2 {
		t.Errorf("truncated = %d, dropped = %d, want 2 and 2", res.Truncated, res.Dropped)
	}
	if got, want := pathIDs(res), []string{"P", "b", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if got := node(t, res, "a"); !got.Start.Equal(at(10)) || !got.End.Equal(at(30)) {
		t.Errorf("a = %v to %v, want 10s to 30s", got.Start, got.End)
	}
	if got := node(t, res, "b"); !got.End.Equal(at(50)) {
		t.Errorf("b ends %v, want 50s", got.End)
	}
	if got := node(t, res, "P").Exclusive; got != sec(10) {
		t.Errorf("exclusive of P = %v, want 10s", got)
	}
}

func TestCriticalPath_ExclusiveTimesSumToTheRootWall(t *testing.T) {
	t.Parallel()
	cases := map[string][]Span{
		"fan-out": fanOutSpans(),
		"stamp overlap": {
			span("P", "", 0, 100),
			span("A", "P", 0, 40.0005),
			span("B", "P", 40, 100),
		},
		"nested": {
			span("P", "", 0, 100),
			span("Q", "P", 10, 90),
			span("R", "Q", 20, 60),
			span("S", "Q", 60, 80),
			span("T", "P", 0, 10),
		},
	}
	for name, spans := range cases {
		res := analyze(t, spans)
		if got, want := sumExclusive(res), spans[0].End.Sub(spans[0].Start); got != want {
			t.Errorf("%s: exclusive sum = %v, want %v", name, got, want)
		}
	}
}

func TestCriticalPath_ExclusiveTimesSumToTheRootWallForRandomTrees(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(194))
	for round := 0; round < 300; round++ {
		spans := []Span{span("n0", "", 0, 100)}
		for i := 1; i < 12; i++ {
			start := float64(rng.Intn(1500)-250) / 10
			end := start + float64(rng.Intn(1200))/10
			s := span(fmt.Sprintf("n%d", i), fmt.Sprintf("n%d", rng.Intn(i)), start, end)
			s.Async = rng.Intn(5) == 0
			spans = append(spans, s)
		}
		res := analyze(t, spans)
		if got, want := sumExclusive(res), sec(100); got != want {
			t.Fatalf("round %d: exclusive sum = %v, want %v", round, got, want)
		}
		for _, n := range res.Path {
			if n.Exclusive < 0 || n.Improvement < 0 {
				t.Fatalf("round %d: negative value on %+v", round, n)
			}
		}
	}
}

func TestCriticalPath_SlackAndPotentialImprovement(t *testing.T) {
	t.Parallel()
	res := analyze(t, fanOutSpans())
	if got, want := pathIDs(res), []string{"P", "B", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if got := off(t, res, "C"); got.SkippedBy != "B" || got.Slack != sec(30) {
		t.Errorf("C = %+v, want skipped by B with slack 30s", got)
	}
	if got := off(t, res, "E"); got.SkippedBy != "A" || got.Slack != sec(10) {
		t.Errorf("E = %+v, want skipped by A with slack 10s", got)
	}
	if got := node(t, res, "B").Improvement; got != sec(30) {
		t.Errorf("improvement of B = %v, want 30s", got)
	}
	if got := node(t, res, "A").Improvement; got != sec(10) {
		t.Errorf("improvement of A = %v, want 10s", got)
	}
	exclusive := map[string]time.Duration{"P": sec(10), "A": sec(30), "B": sec(60)}
	for id, want := range exclusive {
		if got := node(t, res, id).Exclusive; got != want {
			t.Errorf("exclusive of %s = %v, want %v", id, got, want)
		}
	}
	if !reflect.DeepEqual(res.Async, []string{"D"}) {
		t.Errorf("async = %v, want [D]", res.Async)
	}
}

func TestCriticalPath_ImprovementOfAChildThatSkippedNothingIsItsWholeTime(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{span("P", "", 0, 100), span("A", "P", 20, 70)})
	if got := node(t, res, "A").Improvement; got != sec(50) {
		t.Errorf("improvement of A = %v, want 50s", got)
	}
}

func TestCriticalPath_StampOverlapStaysOnThePathAndIsTrimmed(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("A", "P", 0, 40.0005),
		span("B", "P", 40, 100),
	})
	if got, want := pathIDs(res), []string{"P", "B", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if res.Trimmed != 1 {
		t.Errorf("trimmed = %d, want 1", res.Trimmed)
	}
	if got := node(t, res, "A").Exclusive; got != sec(40) {
		t.Errorf("exclusive of A = %v, want 40s", got)
	}
	if got := node(t, res, "P").Exclusive; got != 0 {
		t.Errorf("exclusive of P = %v, want 0", got)
	}
}

func TestCriticalPath_WithoutOverlapAllowanceTheOverlappingSiblingIsOffThePath(t *testing.T) {
	t.Parallel()
	spans := []Span{span("P", "", 0, 100), span("A", "P", 0, 40.0005), span("B", "P", 40, 100)}
	res, err := Analyze(spans, "P", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pathIDs(res), []string{"P", "B"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
}

func TestCriticalPath_SlackAndImprovementClampAtZeroAfterATrim(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("B", "P", 40, 100),
		span("A", "P", 0, 40.0005),
		span("X", "P", 0, 40.0004),
	})
	if got := off(t, res, "X"); got.SkippedBy != "A" || got.Slack != 0 {
		t.Errorf("X = %+v, want skipped by A with slack 0", got)
	}
	if got := node(t, res, "A").Improvement; got != 0 {
		t.Errorf("improvement of A = %v, want 0", got)
	}
}

func TestCriticalPath_TrimNeverLeavesAnEndBeforeItsStart(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("B", "P", 40, 100),
		span("A", "P", 40.0004, 40.0005),
	})
	a := node(t, res, "A")
	if a.End.Before(a.Start) || a.Exclusive != 0 {
		t.Errorf("A = %+v, want a zero length span", a)
	}
}

func TestAnalyze_RejectsInvalidInput(t *testing.T) {
	t.Parallel()
	ok := []Span{span("P", "", 0, 10)}
	cases := map[string]struct {
		spans     []Span
		root      string
		allowance time.Duration
	}{
		"duplicate id":       {[]Span{span("P", "", 0, 10), span("P", "", 0, 5)}, "P", allowance},
		"missing root":       {ok, "Q", allowance},
		"end before start":   {[]Span{span("P", "", 10, 0)}, "P", allowance},
		"negative allowance": {ok, "P", -time.Millisecond},
	}
	for name, c := range cases {
		if _, err := Analyze(c.spans, c.root, c.allowance); err == nil {
			t.Errorf("%s: error = nil, want an error", name)
		}
	}
}

func TestAnalyze_SpansOutsideTheRootTreeAreIgnored(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{span("P", "", 0, 10), span("stray", "nobody", 0, 10)})
	if got, want := pathIDs(res), []string{"P"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
}

func exact(id, parent string, start, end time.Duration) Span {
	return Span{ID: id, Parent: parent, Start: epoch.Add(start), End: epoch.Add(end)}
}

func analyzeWith(t *testing.T, spans []Span, allow time.Duration) Result {
	t.Helper()
	res, err := Analyze(spans, spans[0].ID, allow)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return res
}

func TestCriticalPath_AGrandchildOnThePathIsOnTheRootPath(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("Q", "P", 0, 100),
		span("R", "Q", 10, 100),
		span("S", "R", 20, 100),
	})
	if got, want := pathIDs(res), []string{"P", "Q", "R", "S"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	exclusive := map[string]time.Duration{"P": 0, "Q": sec(10), "R": sec(10), "S": sec(80)}
	for id, want := range exclusive {
		if got := node(t, res, id).Exclusive; got != want {
			t.Errorf("exclusive of %s = %v, want %v", id, got, want)
		}
	}
}

func TestCriticalPath_ChildrenOfATrimmedParentAreCutToItsTrimmedBounds(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("B", "P", 40, 100),
		span("A", "P", 0, 40.0005),
		span("A1", "A", 10, 40.0005),
	})
	if got, want := pathIDs(res), []string{"P", "B", "A", "A1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
	if res.Trimmed != 1 || res.Truncated != 1 {
		t.Errorf("trimmed = %d, truncated = %d, want 1 and 1", res.Trimmed, res.Truncated)
	}
	if got := node(t, res, "A").Exclusive; got != sec(10) {
		t.Errorf("exclusive of A = %v, want 10s", got)
	}
	if got := node(t, res, "A1"); got.Exclusive != sec(30) || !got.End.Equal(at(40)) {
		t.Errorf("A1 = %+v, want 30s exclusive ending at 40s", got)
	}
}

func TestAnalyze_ARootThatNamesAParentInItsOwnTreeDoesNotLoop(t *testing.T) {
	t.Parallel()
	cases := map[string][]Span{
		"self parent":        {span("P", "P", 0, 100), span("A", "P", 0, 50)},
		"descendant parent":  {span("P", "A", 0, 100), span("A", "P", 0, 50)},
		"grandchild parent":  {span("P", "G", 0, 100), span("A", "P", 0, 50), span("G", "A", 0, 50)},
		"cycle off the root": {span("P", "", 0, 100), span("X", "Y", 0, 10), span("Y", "X", 0, 10)},
		"self parent child":  {span("P", "", 0, 100), span("X", "X", 0, 10)},
	}
	for name, spans := range cases {
		res := analyze(t, spans)
		if res.Path[0].ID != "P" || res.Path[0].Improvement != 0 {
			t.Errorf("%s: root = %+v, want P with no improvement", name, res.Path[0])
		}
		seen := map[string]bool{}
		for _, n := range res.Path {
			if seen[n.ID] {
				t.Errorf("%s: span %s is on the path twice: %v", name, n.ID, pathIDs(res))
			}
			seen[n.ID] = true
		}
		if got, want := sumExclusive(res), sec(100); got != want {
			t.Errorf("%s: exclusive sum = %v, want %v", name, got, want)
		}
	}
}

func TestAnalyze_ARootWithAParentInItsTreeWalksTheSameChildren(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{span("P", "A", 0, 100), span("A", "P", 0, 50)})
	if got, want := pathIDs(res), []string{"P", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %v, want %v", got, want)
	}
}

func TestCriticalPath_TheRootHasNoImprovement(t *testing.T) {
	t.Parallel()
	res := analyze(t, fanOutSpans())
	if got := node(t, res, "P").Improvement; got != 0 {
		t.Errorf("improvement of the root = %v, want 0", got)
	}
}

func TestCriticalPath_ImprovementIsMeasuredAgainstTheLatestSkippedSibling(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("X", "P", 0, 40),
		span("Y", "P", 0, 90),
		span("Z", "P", 0, 60),
		span("W", "P", 0, 50),
	})
	if got := node(t, res, "Y").Improvement; got != sec(30) {
		t.Errorf("improvement of Y = %v, want 30s", got)
	}
}

func TestCriticalPath_SerialChildrenCostNoTrimAndNoCut(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 0, 100),
		span("S1", "P", 0, 30),
		span("S2", "P", 30, 60),
		span("S3", "P", 60, 100),
	})
	if res.Trimmed != 0 || res.Truncated != 0 || res.Dropped != 0 {
		t.Errorf("trimmed = %d, truncated = %d, dropped = %d, want 0 each", res.Trimmed, res.Truncated, res.Dropped)
	}
}

func TestCriticalPath_TheOverlapAllowanceBoundaryIsInclusive(t *testing.T) {
	t.Parallel()
	forty := 40 * time.Second
	cases := map[string]struct {
		allow       time.Duration
		aEnd        time.Duration
		wantPath    []string
		wantTrimmed int
	}{
		"zero allowance, serial touch":  {0, forty, []string{"P", "B", "A"}, 0},
		"5ms allowance at the boundary": {5 * time.Millisecond, forty + 5*time.Millisecond, []string{"P", "B", "A"}, 1},
		"5ms allowance past the boundary": {
			5 * time.Millisecond, forty + 5*time.Millisecond + time.Nanosecond, []string{"P", "B"}, 0,
		},
		"zero allowance, one ns over": {0, forty + time.Nanosecond, []string{"P", "B"}, 0},
	}
	for name, c := range cases {
		res := analyzeWith(t, []Span{
			exact("P", "", 0, 100*time.Second),
			exact("A", "P", 0, c.aEnd),
			exact("B", "P", forty, 100*time.Second),
		}, c.allow)
		if got := pathIDs(res); !reflect.DeepEqual(got, c.wantPath) {
			t.Errorf("%s: path = %v, want %v", name, got, c.wantPath)
		}
		if res.Trimmed != c.wantTrimmed {
			t.Errorf("%s: trimmed = %d, want %d", name, res.Trimmed, c.wantTrimmed)
		}
	}
}

func TestCriticalPath_ASpanThatOverflowsBothEndsIsCountedOnce(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{span("P", "", 10, 50), span("both", "P", 0, 70)})
	if res.Truncated != 1 || res.Dropped != 0 {
		t.Errorf("truncated = %d, dropped = %d, want 1 and 0", res.Truncated, res.Dropped)
	}
	if got := node(t, res, "both"); !got.Start.Equal(at(10)) || !got.End.Equal(at(50)) {
		t.Errorf("both = %v to %v, want 10s to 50s", got.Start, got.End)
	}
}

func TestCriticalPath_AChildThatOnlyTouchesABoundIsCutNotDropped(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 10, 50),
		span("left", "P", 0, 10),
		span("right", "P", 50, 70),
	})
	if res.Truncated != 2 || res.Dropped != 0 {
		t.Errorf("truncated = %d, dropped = %d, want 2 and 0", res.Truncated, res.Dropped)
	}
	if got, want := sumExclusive(res), sec(40); got != want {
		t.Errorf("exclusive sum = %v, want %v", got, want)
	}
}

func TestCriticalPath_AnAsyncChildIsCutOrDroppedBeforeItIsPruned(t *testing.T) {
	t.Parallel()
	res := analyze(t, []Span{
		span("P", "", 10, 50),
		asyncSpan("over", "P", 35, 70),
		asyncSpan("out", "P", 60, 80),
	})
	if res.Truncated != 1 || res.Dropped != 1 {
		t.Errorf("truncated = %d, dropped = %d, want 1 and 1", res.Truncated, res.Dropped)
	}
	if !reflect.DeepEqual(res.Async, []string{"over"}) {
		t.Errorf("async = %v, want [over]", res.Async)
	}
}
