package research

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type amplifyKB struct {
	out   []Lesson
	err   error
	calls int
}

func (a *amplifyKB) Lookup(context.Context, Query) ([]Lesson, error) {
	a.calls++
	return a.out, a.err
}

type amplifySink struct {
	records []ShadowRecord
	err     error
}

func (a *amplifySink) Record(_ context.Context, r ShadowRecord) error {
	a.records = append(a.records, r)
	return a.err
}

func amplifyLessons(idList ...string) []Lesson {
	out := make([]Lesson, 0, len(idList))
	for _, id := range idList {
		out = append(out, Lesson{ID: id})
	}
	return out
}

func TestAmplify_FuseRRFNoInputsIsNil(t *testing.T) {
	t.Parallel()
	if got := FuseRRF(60); got != nil {
		t.Errorf("FuseRRF with no lists = %v, want nil", got)
	}
}

func TestAmplify_FuseRRFDropsEmptyIDsAndCountsRepeatsOnce(t *testing.T) {
	t.Parallel()
	list := []Lesson{{ID: ""}, {ID: "a"}, {ID: "b"}, {ID: "a"}}
	got := ids(FuseRRF(60, list))
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fused = %v, want %v", got, want)
	}
}

func TestAmplify_FuseRRFSharedDocumentBeatsSingleListLeader(t *testing.T) {
	t.Parallel()
	first := amplifyLessons("solo-a", "shared")
	second := amplifyLessons("solo-b", "shared")
	got := ids(FuseRRF(60, first, second))
	if want := []string{"shared", "solo-a", "solo-b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fused = %v, want %v", got, want)
	}
}

func TestAmplify_FuseRRFTieBreaksByBestRankThenID(t *testing.T) {
	t.Parallel()
	first := amplifyLessons("b", "a")
	second := amplifyLessons("a", "b")
	got := ids(FuseRRF(60, first, second))
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("equal-score tie = %v, want %v", got, want)
	}
}

func TestAmplify_FuseRRFNonPositiveKUsesDefault(t *testing.T) {
	t.Parallel()
	lists := [][]Lesson{amplifyLessons("x", "y", "z"), amplifyLessons("z", "y")}
	want := ids(FuseRRF(RRFDefaultK, lists...))
	for _, k := range []int{0, -7} {
		if got := ids(FuseRRF(k, lists...)); !reflect.DeepEqual(got, want) {
			t.Errorf("k=%d fused = %v, want default-k result %v", k, got, want)
		}
	}
}

func TestAmplify_FuseRRFKeepsLessonFromFirstListWhereItAppears(t *testing.T) {
	t.Parallel()
	first := []Lesson{{ID: "a", Pattern: "from-first"}}
	second := []Lesson{{ID: "a", Pattern: "from-second"}}
	got := FuseRRF(60, first, second)
	if len(got) != 1 || got[0].Pattern != "from-first" {
		t.Errorf("fused = %+v, want the first list's lesson value", got)
	}
}

func TestAmplify_NewFusedKBRefusals(t *testing.T) {
	t.Parallel()
	if _, err := NewFusedKB(5, 60); !errors.Is(err, ErrNoSources) {
		t.Errorf("no sources: err = %v, want ErrNoSources", err)
	}
	if _, err := NewFusedKB(5, 60, &amplifyKB{}, nil); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil source: err = %v, want ErrNilSource", err)
	}
}

func TestAmplify_FusedKBTruncatesToRecallK(t *testing.T) {
	t.Parallel()
	src := &amplifyKB{out: amplifyLessons("a", "b", "c", "d")}
	kb, err := NewFusedKB(2, 0, src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := kb.Lookup(context.Background(), Query{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(ids(got), want) {
		t.Errorf("fused = %v, want %v", ids(got), want)
	}
}

func TestAmplify_FusedKBSourceErrorIsWrappedAndNilResult(t *testing.T) {
	t.Parallel()
	boom := errors.New("source down")
	kb, err := NewFusedKB(5, 60, &amplifyKB{out: amplifyLessons("a")}, &amplifyKB{err: boom})
	if err != nil {
		t.Fatal(err)
	}
	got, err := kb.Lookup(context.Background(), Query{})
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want it to wrap the source error", err)
	}
	if got != nil {
		t.Errorf("result = %v, want nil on source error", got)
	}
}

func TestAmplify_NewShadowKBRefusals(t *testing.T) {
	t.Parallel()
	good := &amplifyKB{}
	sink := &amplifySink{}
	if _, err := NewShadowKB(nil, good, sink, nil); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil current: err = %v", err)
	}
	if _, err := NewShadowKB(good, nil, sink, nil); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil candidate: err = %v", err)
	}
	if _, err := NewShadowKB(good, good, nil, nil); !errors.Is(err, ErrNilSink) {
		t.Errorf("nil sink: err = %v", err)
	}
}

func TestAmplify_ShadowCandidateErrorRecordedNotReturned(t *testing.T) {
	t.Parallel()
	current := &amplifyKB{out: amplifyLessons("cur-1", "cur-2")}
	candidate := &amplifyKB{err: errors.New("ranker broke")}
	sink := &amplifySink{}
	fixed := time.Date(2026, 11, 28, 1, 2, 3, 0, time.UTC)
	kb, err := NewShadowKB(current, candidate, sink, func() time.Time { return fixed })
	if err != nil {
		t.Fatal(err)
	}
	got, err := kb.Lookup(context.Background(), Query{FailureMode: "x"})
	if err != nil {
		t.Fatalf("Lookup returned candidate error: %v", err)
	}
	if !reflect.DeepEqual(ids(got), []string{"cur-1", "cur-2"}) {
		t.Errorf("result = %v, want the current list", ids(got))
	}
	if len(sink.records) != 1 {
		t.Fatalf("records = %d, want 1", len(sink.records))
	}
	rec := sink.records[0]
	if rec.Schema != ShadowSchema {
		t.Errorf("schema = %q, want %q", rec.Schema, ShadowSchema)
	}
	if rec.At != "2026-11-28T01:02:03Z" {
		t.Errorf("at = %q, want RFC 3339 UTC from the injected clock", rec.At)
	}
	if rec.CandidateError == "" {
		t.Error("candidate error not recorded")
	}
	if !reflect.DeepEqual(rec.Current, []string{"cur-1", "cur-2"}) {
		t.Errorf("record current = %v", rec.Current)
	}
}

func TestAmplify_ShadowCurrentErrorSkipsCandidateAndRecord(t *testing.T) {
	t.Parallel()
	boom := errors.New("current down")
	current := &amplifyKB{err: boom}
	candidate := &amplifyKB{out: amplifyLessons("c")}
	sink := &amplifySink{}
	kb, err := NewShadowKB(current, candidate, sink, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kb.Lookup(context.Background(), Query{}); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the current error unchanged", err)
	}
	if candidate.calls != 0 {
		t.Errorf("candidate calls = %d, want 0", candidate.calls)
	}
	if len(sink.records) != 0 {
		t.Errorf("records = %d, want 0", len(sink.records))
	}
}

func TestAmplify_ShadowSinkErrorKeptNotReturned(t *testing.T) {
	t.Parallel()
	sinkErr := errors.New("disk full")
	sink := &amplifySink{err: sinkErr}
	kb, err := NewShadowKB(&amplifyKB{out: amplifyLessons("a")}, &amplifyKB{out: amplifyLessons("b")}, sink, nil)
	if err != nil {
		t.Fatal(err)
	}
	if kb.LastSinkError() != nil {
		t.Error("LastSinkError before any lookup must be nil")
	}
	got, err := kb.Lookup(context.Background(), Query{})
	if err != nil {
		t.Fatalf("sink error leaked to caller: %v", err)
	}
	if !reflect.DeepEqual(ids(got), []string{"a"}) {
		t.Errorf("result = %v", ids(got))
	}
	if !errors.Is(kb.LastSinkError(), sinkErr) {
		t.Errorf("LastSinkError = %v, want the sink error", kb.LastSinkError())
	}
}

func TestAmplify_NewKBStageRefusals(t *testing.T) {
	t.Parallel()
	if _, err := NewKB(KBConfig{Stage: RankerStage("candidate")}); !errors.Is(err, ErrUnknownStage) {
		t.Errorf("candidate stage: err = %v, want ErrUnknownStage", err)
	}
	if _, err := NewKB(KBConfig{Stage: StageShadow}); !errors.Is(err, ErrNoShadowPath) {
		t.Errorf("shadow without path: err = %v, want ErrNoShadowPath", err)
	}
}

func TestAmplify_NewKBEmptyStageEqualsCurrent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "one", "zephyr alpha", 0.5, "x")
	q := Query{FailureMode: "zephyr"}
	empty, err := NewKB(KBConfig{Roots: []string{dir}, RecallK: 3})
	if err != nil {
		t.Fatal(err)
	}
	current, err := NewKB(KBConfig{Roots: []string{dir}, RecallK: 3, Stage: StageCurrent})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rankedIDs(t, empty, q), rankedIDs(t, current, q)) {
		t.Error("empty stage must behave as the current stage")
	}
}

func TestAmplify_NDJSONSinkCreatesParentAndAppendsOneLinePerRecord(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "nested", "deeper", "shadow.ndjson")
	sink := NewNDJSONShadowSink(path)
	for _, id := range []string{"a", "b", "c"} {
		rec := ShadowRecord{Schema: ShadowSchema, Current: []string{id}}
		if err := sink.Record(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3: %q", len(lines), raw)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Error("last record must end with a newline")
	}
}

func TestAmplify_BM25RecallKNonPositiveDefaultsToFive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		writeBM25Lesson(t, dir, id, "zephyr alpha", 0.5, "x")
	}
	for _, k := range []int{0, -3} {
		got := rankedIDs(t, NewBM25KB([]string{dir}, k), Query{FailureMode: "zephyr"})
		if len(got) != 5 {
			t.Errorf("recallK=%d returned %d results, want 5", k, len(got))
		}
	}
}

func TestAmplify_BM25NoRootsReturnsEmptyNonNil(t *testing.T) {
	t.Parallel()
	got, err := NewBM25KB(nil, 5).Lookup(context.Background(), Query{FailureMode: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("result = %#v, want empty non-nil", got)
	}
}
