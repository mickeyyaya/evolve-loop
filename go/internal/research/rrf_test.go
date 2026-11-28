package research

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func lessons(idList ...string) []Lesson {
	out := make([]Lesson, len(idList))
	for i, id := range idList {
		out[i] = Lesson{ID: id}
	}
	return out
}

func TestRRF_DefaultKIsSixty(t *testing.T) {
	if RRFDefaultK != 60 {
		t.Errorf("RRFDefaultK = %d, want 60", RRFDefaultK)
	}
}

func TestRRF_SingleListKeepsOrderDedupsAndDropsEmptyIDs(t *testing.T) {
	got := ids(FuseRRF(60, lessons("b", "", "a", "b", "c")))
	if want := []string{"b", "a", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("single list fused = %v, want %v", got, want)
	}
}

func TestRRF_DocumentInTwoListsOutranksSingleListLeader(t *testing.T) {
	got := ids(FuseRRF(60, lessons("b", "a"), lessons("c", "a")))
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fused = %v, want %v", got, want)
	}
}

func TestRRF_KChangesTheOrder(t *testing.T) {
	l1 := lessons("a", "p", "q", "r", "b")
	l2 := lessons("s", "t", "u", "v", "b")
	cases := []struct {
		k    int
		want string
	}{{60, "b"}, {0, "b"}, {-5, "b"}, {1, "a"}}
	for _, tc := range cases {
		if got := FuseRRF(tc.k, l1, l2)[0].ID; got != tc.want {
			t.Errorf("k=%d leader = %q, want %q", tc.k, got, tc.want)
		}
	}
}

func TestRRF_ListOrderDoesNotChangeFusedOrder(t *testing.T) {
	l1, l2 := lessons("a", "b", "c"), lessons("c", "b", "d")
	fwd := ids(FuseRRF(60, l1, l2))
	rev := ids(FuseRRF(60, l2, l1))
	if !reflect.DeepEqual(fwd, rev) {
		t.Errorf("fused order depends on list order: %v vs %v", fwd, rev)
	}
}

func TestRRF_TieBreaksByBestRankThenID(t *testing.T) {
	got := ids(FuseRRF(60, lessons("b", "a"), lessons("a", "b")))
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tie order = %v, want %v", got, want)
	}
}

func TestRRF_ReturnedLessonComesFromFirstListWithID(t *testing.T) {
	first := []Lesson{{ID: "a", Pattern: "from-first"}}
	second := []Lesson{{ID: "a", Pattern: "from-second"}}
	if got := FuseRRF(60, first, second); len(got) != 1 || got[0].Pattern != "from-first" {
		t.Errorf("fused = %+v, want the first list's value", got)
	}
}

func TestRRF_NoInputsReturnsNil(t *testing.T) {
	if got := FuseRRF(60); got != nil {
		t.Errorf("no lists = %v, want nil", got)
	}
}

func TestRRF_FusedKBSentinelErrors(t *testing.T) {
	if _, err := NewFusedKB(5, 60); !errors.Is(err, ErrNoSources) {
		t.Errorf("no sources error = %v, want ErrNoSources", err)
	}
	if _, err := NewFusedKB(5, 60, stubKB{}, nil); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil source error = %v, want ErrNilSource", err)
	}
}

func TestRRF_FusedKBFusesTruncatesAndPropagatesSourceError(t *testing.T) {
	one := stubKB{results: map[string][]string{"m": {"b", "a", "x1", "x2"}}}
	two := stubKB{results: map[string][]string{"m": {"c", "a", "y1"}}}
	fused, err := NewFusedKB(3, 60, one, two)
	if err != nil {
		t.Fatalf("NewFusedKB: %v", err)
	}
	got, err := fused.Lookup(context.Background(), Query{FailureMode: "m"})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(ids(got), want) {
		t.Errorf("fused lookup = %v, want %v (truncated to recallK=3)", ids(got), want)
	}

	boom := errors.New("boom")
	failing, err := NewFusedKB(3, 60, one, stubKB{err: boom})
	if err != nil {
		t.Fatalf("NewFusedKB: %v", err)
	}
	if res, err := failing.Lookup(context.Background(), Query{FailureMode: "m"}); !errors.Is(err, boom) || res != nil {
		t.Errorf("source error = (%v, %v), want (nil, wrapped boom)", res, err)
	}
}

func TestRRF_FusedKBDefaultsNonPositiveRecallAndK(t *testing.T) {
	src := stubKB{results: map[string][]string{"m": {"a", "b", "c", "d", "e", "f", "g"}}}
	fused, err := NewFusedKB(0, 0, src)
	if err != nil {
		t.Fatalf("NewFusedKB: %v", err)
	}
	got, _ := fused.Lookup(context.Background(), Query{FailureMode: "m"})
	if len(got) != maxResults {
		t.Errorf("recallK=0 returned %d, want %d", len(got), maxResults)
	}
}

func TestRRF_FusedKBOverBM25AndFileKBIsDeterministic(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "a-doc", "zephyr alpha beta", 0.5, "audit")
	writeBM25Lesson(t, dir, "b-doc", "build alpha beta", 0.5, "audit")
	fused, err := NewFusedKB(5, RRFDefaultK, NewBM25KB([]string{dir}, 20), NewFileKBWithRecall([]string{dir}, 20))
	if err != nil {
		t.Fatalf("NewFusedKB: %v", err)
	}
	q := Query{FailureMode: "zephyr build"}
	first := rankedIDs(t, fused, q)
	if len(first) != 2 || first[0] != "a-doc" {
		t.Errorf("fused = %v, want a-doc then b-doc", first)
	}
	if again := rankedIDs(t, fused, q); !reflect.DeepEqual(first, again) {
		t.Errorf("second run %v differs from %v", again, first)
	}
}

func TestFusedKB_AllSourcesEmptyYieldsEmptyNonNil(t *testing.T) {
	t.Parallel()
	fused, err := NewFusedKB(3, 60, stubKB{}, stubKB{})
	if err != nil {
		t.Fatalf("NewFusedKB: %v", err)
	}
	got, err := fused.Lookup(context.Background(), Query{FailureMode: "m"})
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("lookup = (%v, %v), want (empty non-nil, nil)", got, err)
	}
}
