package research

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func writeBM25Lesson(t *testing.T, dir, id, description string, confidence float64, failedStep string) {
	t.Helper()
	body := fmt.Sprintf("- id: %s\n  description: %q\n  confidence: %v\n  failureContext:\n    failedStep: %s\n", id, description, confidence, failedStep)
	writeLesson(t, dir, id+".yaml", body)
}

func rankedIDs(t *testing.T, kb KB, q Query) []string {
	t.Helper()
	got, err := kb.Lookup(context.Background(), q)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	return ids(got)
}

func TestBM25_RareTermOutranksCommonTerm(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "c-doc", "build gamma delta", 0.5, "x")
	writeBM25Lesson(t, dir, "b-doc", "build alpha beta", 0.5, "x")
	writeBM25Lesson(t, dir, "a-doc", "zephyr alpha beta", 0.5, "x")

	got := rankedIDs(t, NewBM25KB([]string{dir}, 5), Query{FailureMode: "zephyr build"})

	want := []string{"a-doc", "b-doc", "c-doc"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("BM25 order = %v, want %v (rare term first, tie by id)", got, want)
	}
}

func TestBM25_TieBreaksByConfidenceThenID(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "z-high", "zephyr alpha beta", 0.9, "x")
	writeBM25Lesson(t, dir, "a-low", "zephyr alpha beta", 0.4, "x")
	writeBM25Lesson(t, dir, "m-low", "zephyr alpha beta", 0.4, "x")

	got := rankedIDs(t, NewBM25KB([]string{dir}, 5), Query{FailureMode: "zephyr"})

	want := []string{"z-high", "a-low", "m-low"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("BM25 tie order = %v, want %v", got, want)
	}
}

func TestBM25_LengthNormalizationFollowsB(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "a-long", "zephyr one two three four five six seven eight nine ten", 0.5, "x")
	writeBM25Lesson(t, dir, "b-short", "zephyr one", 0.5, "x")
	q := Query{FailureMode: "zephyr"}

	normalised := rankedIDs(t, NewBM25KB([]string{dir}, 5), q)
	flat := rankedIDs(t, NewBM25KBWithParams([]string{dir}, 5, BM25Params{K1: 1.2, B: 0}), q)

	if want := []string{"b-short", "a-long"}; !reflect.DeepEqual(normalised, want) {
		t.Errorf("default B order = %v, want %v (shorter document first)", normalised, want)
	}
	if want := []string{"a-long", "b-short"}; !reflect.DeepEqual(flat, want) {
		t.Errorf("B=0 order = %v, want %v (length ignored, tie by id)", flat, want)
	}
}

func TestBM25_DefaultParamsAndOutOfRangeFallback(t *testing.T) {
	if got, want := DefaultBM25Params(), (BM25Params{K1: 1.2, B: 0.75}); got != want {
		t.Fatalf("DefaultBM25Params() = %+v, want %+v", got, want)
	}
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "a-long", "zephyr one two three four five six seven eight nine ten", 0.5, "x")
	writeBM25Lesson(t, dir, "b-short", "zephyr one", 0.5, "x")
	q := Query{FailureMode: "zephyr"}
	want := rankedIDs(t, NewBM25KB([]string{dir}, 5), q)

	for _, p := range []BM25Params{{K1: 0, B: 0.75}, {K1: -1, B: 0.75}, {K1: 1.2, B: -0.1}, {K1: 1.2, B: 1.5}} {
		if got := rankedIDs(t, NewBM25KBWithParams([]string{dir}, 5, p), q); !reflect.DeepEqual(got, want) {
			t.Errorf("params %+v order = %v, want default order %v", p, got, want)
		}
	}
}

func TestBM25_StepMatchRanksWithoutTerms(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "on-step", "unrelated words here", 0.5, "audit")
	writeBM25Lesson(t, dir, "off-step", "other words there", 0.5, "build")

	got := rankedIDs(t, NewBM25KB([]string{dir}, 5), Query{Source: "audit"})

	if want := []string{"on-step"}; !reflect.DeepEqual(got, want) {
		t.Errorf("step-only query = %v, want %v", got, want)
	}
}

func TestBM25_ZeroScoreExcludedAndRecallKBounds(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 8; i++ {
		writeBM25Lesson(t, dir, fmt.Sprintf("hit-%d", i), "zephyr alpha beta", 0.5, "x")
	}
	writeBM25Lesson(t, dir, "miss", "nothing relevant", 0.5, "x")
	q := Query{FailureMode: "zephyr"}

	if got := rankedIDs(t, NewBM25KB([]string{dir}, 3), q); len(got) != 3 {
		t.Errorf("recallK=3 returned %v, want 3 results", got)
	}
	if got := rankedIDs(t, NewBM25KB([]string{dir}, 0), q); len(got) != maxResults {
		t.Errorf("recallK=0 returned %d results, want default %d", len(got), maxResults)
	}
	for _, id := range rankedIDs(t, NewBM25KB([]string{dir}, 50), q) {
		if id == "miss" {
			t.Errorf("zero-score lesson %q was returned", id)
		}
	}
}

func TestBM25_DedupsByIDFirstRootWins(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeBM25Lesson(t, first, "dup", "zephyr first copy", 0.5, "x")
	writeBM25Lesson(t, second, "dup", "zephyr second copy", 0.5, "x")

	got, err := NewBM25KB([]string{first, second}, 5).Lookup(context.Background(), Query{FailureMode: "zephyr"})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(got) != 1 || got[0].Description != "zephyr first copy" {
		t.Errorf("dedup returned %+v, want only the first-root copy", got)
	}
}

func TestBM25_EmptyCorpusAndNoTermsReturnEmptyNoError(t *testing.T) {
	got, err := NewBM25KB(nil, 5).Lookup(context.Background(), Query{FailureMode: "zephyr"})
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("empty corpus = (%v, %v), want ([] non-nil, nil)", got, err)
	}
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "doc", "zephyr", 0.5, "x")
	if got := rankedIDs(t, NewBM25KB([]string{dir}, 5), Query{}); len(got) != 0 {
		t.Errorf("empty query returned %v, want none", got)
	}
}

func TestBM25_CancelledContextReturnsWrappedError(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "doc", "zephyr", 0.5, "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewBM25KB([]string{dir}, 5).Lookup(ctx, Query{FailureMode: "zephyr"})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled lookup error = %v, want it to wrap context.Canceled", err)
	}
}

func TestBM25_DeterministicAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		writeBM25Lesson(t, dir, fmt.Sprintf("d-%d", i), "zephyr common words appear", 0.5, "x")
	}
	kb := NewBM25KB([]string{dir}, 5)
	q := Query{FailureMode: "zephyr common"}

	first := rankedIDs(t, kb, q)
	for i := 0; i < 5; i++ {
		if got := rankedIDs(t, kb, q); !reflect.DeepEqual(got, first) {
			t.Fatalf("run %d order %v differs from %v", i, got, first)
		}
	}
}

func TestBM25_SatisfiesKBInterface(t *testing.T) {
	var kb KB = NewBM25KB(nil, 5)
	if _, err := kb.Lookup(context.Background(), Query{}); err != nil {
		t.Errorf("Lookup through KB: %v", err)
	}
}

func TestBM25_SkipsMalformedLessonFilesAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLesson(t, dir, "bad.yaml", "- id: [unterminated\n")
	writeBM25Lesson(t, dir, "good", "zephyr", 0.5, "x")
	got := rankedIDs(t, NewBM25KB([]string{dir}, 5), Query{FailureMode: "zephyr"})
	if want := []string{"good"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lookup = %v, want %v", got, want)
	}
}
