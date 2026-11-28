package research

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type recordingSink struct {
	records []ShadowRecord
	err     error
}

func (s *recordingSink) Record(_ context.Context, r ShadowRecord) error {
	s.records = append(s.records, r)
	return s.err
}

type countingKB struct {
	inner KB
	calls int
}

func (c *countingKB) Lookup(ctx context.Context, q Query) ([]Lesson, error) {
	c.calls++
	return c.inner.Lookup(ctx, q)
}

var shadowFixedTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func fixedClock() time.Time { return shadowFixedTime }

func readShadowRecords(t *testing.T, path string) []ShadowRecord {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var out []ShadowRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<20)
	for sc.Scan() {
		var r ShadowRecord
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("decode line %q: %v", sc.Text(), err)
		}
		out = append(out, r)
	}
	return out
}

func TestShadow_ReturnsCurrentResultAndRecordsBothLists(t *testing.T) {
	current := stubKB{results: map[string][]string{"m": {"a", "b"}}}
	candidate := stubKB{results: map[string][]string{"m": {"b", "c", "a"}}}
	sink := &recordingSink{}
	shadow, err := NewShadowKB(current, candidate, sink, fixedClock)
	if err != nil {
		t.Fatalf("NewShadowKB: %v", err)
	}
	q := Query{Source: "audit", FailureMode: "m", Keywords: []string{"k1"}}

	got, err := shadow.Lookup(context.Background(), q)

	if err != nil || !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
		t.Fatalf("Lookup = (%v, %v), want the current result [a b]", ids(got), err)
	}
	if len(sink.records) != 1 {
		t.Fatalf("sink got %d records, want 1", len(sink.records))
	}
	r := sink.records[0]
	want := ShadowRecord{Schema: ShadowSchema, At: "2026-01-02T03:04:05Z", Query: q, Current: []string{"a", "b"}, Candidate: []string{"b", "c", "a"}}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("record = %+v, want %+v", r, want)
	}
	if ShadowSchema != "evolve.kb.shadow/1" {
		t.Errorf("ShadowSchema = %q", ShadowSchema)
	}
}

func TestShadow_CandidateErrorIsRecordedNotReturned(t *testing.T) {
	boom := errors.New("candidate boom")
	current := stubKB{results: map[string][]string{"m": {"a"}}}
	sink := &recordingSink{}
	shadow, _ := NewShadowKB(current, stubKB{err: boom}, sink, fixedClock)

	got, err := shadow.Lookup(context.Background(), Query{FailureMode: "m"})

	if err != nil || !reflect.DeepEqual(ids(got), []string{"a"}) {
		t.Fatalf("Lookup = (%v, %v), want ([a], nil)", ids(got), err)
	}
	if len(sink.records) != 1 || sink.records[0].CandidateError == "" || len(sink.records[0].Candidate) != 0 {
		t.Errorf("record = %+v, want CandidateError set and no candidate ids", sink.records)
	}
}

func TestShadow_SinkErrorIsKeptNotReturned(t *testing.T) {
	sinkErr := errors.New("disk full")
	current := stubKB{results: map[string][]string{"m": {"a"}}}
	shadow, _ := NewShadowKB(current, stubKB{results: map[string][]string{"m": {"a"}}}, &recordingSink{err: sinkErr}, fixedClock)

	got, err := shadow.Lookup(context.Background(), Query{FailureMode: "m"})

	if err != nil || !reflect.DeepEqual(ids(got), []string{"a"}) {
		t.Fatalf("Lookup = (%v, %v), want ([a], nil)", ids(got), err)
	}
	if !errors.Is(shadow.LastSinkError(), sinkErr) {
		t.Errorf("LastSinkError() = %v, want it to wrap the sink error", shadow.LastSinkError())
	}
}

func TestShadow_CurrentErrorReturnedUnchangedAndWritesNoRecord(t *testing.T) {
	boom := errors.New("current boom")
	sink := &recordingSink{}
	candidate := &countingKB{inner: stubKB{results: map[string][]string{"m": {"a"}}}}
	shadow, _ := NewShadowKB(stubKB{err: boom}, candidate, sink, fixedClock)

	got, err := shadow.Lookup(context.Background(), Query{FailureMode: "m"})

	if !errors.Is(err, boom) || got != nil {
		t.Errorf("Lookup = (%v, %v), want (nil, boom)", got, err)
	}
	if len(sink.records) != 0 {
		t.Errorf("a current error wrote %d records, want 0", len(sink.records))
	}
	if candidate.calls != 0 {
		t.Errorf("candidate ran %d times after a current error, want 0", candidate.calls)
	}
}

func TestShadow_ConstructorRefusals(t *testing.T) {
	ok := stubKB{}
	sink := &recordingSink{}
	if _, err := NewShadowKB(nil, ok, sink, nil); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil current error = %v, want ErrNilSource", err)
	}
	if _, err := NewShadowKB(ok, nil, sink, nil); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil candidate error = %v, want ErrNilSource", err)
	}
	if _, err := NewShadowKB(ok, ok, nil, nil); !errors.Is(err, ErrNilSink) {
		t.Errorf("nil sink error = %v, want ErrNilSink", err)
	}
	if shadow, err := NewShadowKB(ok, ok, sink, nil); err != nil || shadow == nil {
		t.Errorf("nil clock = (%v, %v), want a usable ShadowKB", shadow, err)
	}
}

func TestShadow_NDJSONSinkAppendsOneLinePerRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "kb-shadow.ndjson")
	sink := NewNDJSONShadowSink(path)
	first := ShadowRecord{Schema: ShadowSchema, At: "2026-01-02T03:04:05Z", Query: Query{FailureMode: "one"}, Current: []string{"a"}, Candidate: []string{"b"}}
	second := ShadowRecord{Schema: ShadowSchema, At: "2026-01-02T03:04:06Z", Query: Query{FailureMode: "two"}, Current: []string{"c"}, CandidateError: "x"}

	for _, r := range []ShadowRecord{first, second} {
		if err := sink.Record(context.Background(), r); err != nil {
			t.Fatalf("Record: %v", err)
		}
	}

	if got := readShadowRecords(t, path); !reflect.DeepEqual(got, []ShadowRecord{first, second}) {
		t.Errorf("round trip = %+v, want %+v", got, []ShadowRecord{first, second})
	}
}

func TestShadow_NDJSONSinkReportsUnwritablePath(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sink := NewNDJSONShadowSink(filepath.Join(blocker, "kb-shadow.ndjson"))
	if err := sink.Record(context.Background(), ShadowRecord{Schema: ShadowSchema}); err == nil {
		t.Errorf("Record under a regular file succeeded, want an error")
	}
}

func TestNewKB_StageSelectionByData(t *testing.T) {
	roots := []string{t.TempDir()}
	shadowPath := filepath.Join(t.TempDir(), "s.ndjson")
	for _, stage := range []RankerStage{"", StageCurrent} {
		kb, err := NewKB(KBConfig{Roots: roots, RecallK: 5, Stage: stage})
		if err != nil {
			t.Fatalf("stage %q: %v", stage, err)
		}
		if _, ok := kb.(*FileKB); !ok {
			t.Errorf("stage %q built %T, want *FileKB", stage, kb)
		}
	}
	kb, err := NewKB(KBConfig{Roots: roots, RecallK: 5, Stage: StageShadow, ShadowPath: shadowPath, Graph: emptyGraph(t)})
	if err != nil {
		t.Fatalf("shadow: %v", err)
	}
	if _, ok := kb.(*ShadowKB); !ok {
		t.Errorf("shadow stage built %T, want *ShadowKB", kb)
	}
	if StageCurrent != "current" || StageShadow != "shadow" {
		t.Errorf("stage values = %q, %q", StageCurrent, StageShadow)
	}
}

func TestNewKB_Refusals(t *testing.T) {
	roots := []string{t.TempDir()}
	if _, err := NewKB(KBConfig{Roots: roots, Stage: StageShadow}); !errors.Is(err, ErrNoShadowPath) {
		t.Errorf("shadow without a path error = %v, want ErrNoShadowPath", err)
	}
	for _, stage := range []RankerStage{"candidate", "bogus"} {
		if _, err := NewKB(KBConfig{Roots: roots, Stage: stage}); !errors.Is(err, ErrUnknownStage) {
			t.Errorf("stage %q error = %v, want ErrUnknownStage", stage, err)
		}
	}
}

func TestShadow_StageShadowPlanKeepsFileKBResultAndLogsBothRankers(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "a-doc", "zephyr alpha beta", 0.5, "audit")
	writeBM25Lesson(t, dir, "b-doc", "build alpha beta", 0.5, "audit")
	path := filepath.Join(t.TempDir(), "kb-shadow.ndjson")
	kb, err := NewKB(KBConfig{Roots: []string{dir}, RecallK: 5, Stage: StageShadow, ShadowPath: path, Now: fixedClock, Graph: emptyGraph(t)})
	if err != nil {
		t.Fatalf("NewKB: %v", err)
	}
	q := Query{FailureMode: "zephyr build"}

	got := rankedIDs(t, kb, q)

	if want := rankedIDs(t, NewFileKBWithRecall([]string{dir}, 5), q); !reflect.DeepEqual(got, want) {
		t.Errorf("shadow stage plan result = %v, want the FileKB result %v", got, want)
	}
	recs := readShadowRecords(t, path)
	if len(recs) != 1 || !reflect.DeepEqual(recs[0].Current, got) || len(recs[0].Candidate) == 0 {
		t.Errorf("records = %+v, want one record with Current=%v and a non-empty Candidate", recs, got)
	}
}

func TestShadow_NDJSONSinkReportsPathThatIsADirectory(t *testing.T) {
	t.Parallel()
	sink := NewNDJSONShadowSink(t.TempDir())
	if err := sink.Record(context.Background(), ShadowRecord{Schema: ShadowSchema}); err == nil {
		t.Errorf("Record onto a directory succeeded, want an error")
	}
}

func TestShadow_WarnSinkReportsFailureAndPassesItThrough(t *testing.T) {
	t.Parallel()
	boom := errors.New("sink down")
	var warn bytes.Buffer
	sink := warnSink{inner: &recordingSink{err: boom}, warn: &warn}
	if err := sink.Record(context.Background(), ShadowRecord{}); !errors.Is(err, boom) {
		t.Errorf("Record error = %v, want boom", err)
	}
	if !strings.Contains(warn.String(), "sink down") {
		t.Errorf("warning = %q, want it to carry the failure", warn.String())
	}
	var quiet bytes.Buffer
	ok := warnSink{inner: &recordingSink{}, warn: &quiet}
	if err := ok.Record(context.Background(), ShadowRecord{}); err != nil || quiet.Len() != 0 {
		t.Errorf("healthy Record = (%v, %q), want (nil, empty)", err, quiet.String())
	}
}

func TestNewKB_ShadowStageWithWarnWriterStillBuildsShadowKB(t *testing.T) {
	t.Parallel()
	var warn bytes.Buffer
	kb, err := NewKB(KBConfig{Roots: []string{t.TempDir()}, RecallK: 5, Stage: StageShadow, ShadowPath: filepath.Join(t.TempDir(), "s.ndjson"), Warn: &warn, Graph: emptyGraph(t)})
	if err != nil {
		t.Fatalf("NewKB: %v", err)
	}
	if _, ok := kb.(*ShadowKB); !ok {
		t.Errorf("built %T, want *ShadowKB", kb)
	}
}
