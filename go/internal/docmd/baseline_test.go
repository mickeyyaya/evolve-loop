package docmd

import (
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"testing"
)

func identity(r Row) Row { return r }

func TestParseBaseline_ReadsTheMapOrCarriesTheSyntaxError(t *testing.T) {
	t.Parallel()
	got, err := ParseBaseline([]byte(`{"a.md":["x","y"]}`), "label")
	if err != nil || !reflect.DeepEqual(got, Baseline{"a.md": {"x", "y"}}) {
		t.Errorf("ParseBaseline = %v, %v", got, err)
	}
	var syntax *json.SyntaxError
	if _, err := ParseBaseline([]byte("["), "label"); !errors.As(err, &syntax) {
		t.Errorf("a broken baseline: %v, want a syntax error", err)
	}
}

func TestBaseline_ListsARowOfTheSameDocAndKeyOnly(t *testing.T) {
	t.Parallel()
	b := Baseline{"a.md": {"x"}}
	cases := map[Row]bool{{"a.md", "x"}: true, {"a.md", "y"}: false, {"b.md", "x"}: false}
	for row, want := range cases {
		if got := b.Lists(row); got != want {
			t.Errorf("Lists(%v) = %v, want %v", row, got, want)
		}
	}
}

func TestJudge_SplitsItemsIntoOutsideBaselinedAndStale(t *testing.T) {
	t.Parallel()
	items := []Row{{"a.md", "x"}, {"a.md", "new"}, {"a.md", "x"}}
	baseline := Baseline{"a.md": {"x", "gone"}, "b.md": {"y"}, "c.md": {"a", "z"}}
	var got Verdict[Row] = Judge(items, identity, baseline)
	if want := []Row{{"a.md", "gone"}, {"b.md", "y"}, {"c.md", "a"}, {"c.md", "z"}}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("Stale = %v, want %v", got.Stale, want)
	}
	if !reflect.DeepEqual(got.Outside, []Row{{"a.md", "new"}}) || got.Baselined != 2 {
		t.Errorf("Outside = %v, Baselined = %d, want only new and 2", got.Outside, got.Baselined)
	}
	if clean := Judge([]Row{{"a.md", "x"}}, identity, Baseline{"a.md": {"x"}}); clean.Outside != nil || clean.Stale != nil || clean.Baselined != 1 {
		t.Errorf("a listed item with no stale row must be clean: %+v", clean)
	}
}

func TestVerdict_WithinKeepsTheStaleRowsOfTheNamedDocsOnly(t *testing.T) {
	t.Parallel()
	v := Judge(nil, identity, Baseline{"a.md": {"x"}, "b.md": {"y"}})
	if got := v.Within([]string{"b.md"}); !reflect.DeepEqual(got.Stale, []Row{{"b.md", "y"}}) {
		t.Errorf("Stale = %v, want only b.md", got.Stale)
	}
	if none := v.Within(nil); none.Stale != nil || none.Outside != nil {
		t.Errorf("Within(nil) = %+v, want clean", none)
	}
}

func TestVerdict_StaleProblemsNameTheRowAndTheFile(t *testing.T) {
	t.Parallel()
	v := Judge(nil, identity, Baseline{"a.md": {"old"}})
	want := []string{"a.md: baseline row old is stale; remove it from internal/x/baseline.json"}
	if got := v.StaleProblems("internal/x/baseline.json"); !reflect.DeepEqual(got, want) {
		t.Errorf("StaleProblems = %v, want %v", got, want)
	}
}

func reader(files map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		body, ok := files[path]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(body), nil
	}
}

func TestGrownAgainst_RefusesARowThatTheBaseDidNotHold(t *testing.T) {
	t.Parallel()
	base := reader(map[string]string{"go/b.json": `{"a.md":["x"],"b.md":["y"]}`})
	disk := reader(map[string]string{"go/b.json": `{"a.md":["x","z"],"b.md":["y","w"],"c.md":["v"]}`})
	got, err := GrownAgainst(Authority{Path: "go/b.json", Hint: "fix it", AtBase: base, OnDisk: disk})
	want := "a.md: baseline row z is not in the baseline at the base; a baseline only shrinks, so fix it\n" +
		"b.md: baseline row w is not in the baseline at the base; a baseline only shrinks, so fix it\n" +
		"c.md: baseline row v is not in the baseline at the base; a baseline only shrinks, so fix it"
	if err != nil || got != want {
		t.Errorf("GrownAgainst = %q, %v, want %q", got, err, want)
	}
}

func TestGrownAgainst_AShrinkOrAMissingBaseBaselineIsSilent(t *testing.T) {
	t.Parallel()
	disk := reader(map[string]string{"p": `{"a.md":["x"]}`})
	shrunk := reader(map[string]string{"p": `{"a.md":["x","y"]}`})
	if got, err := GrownAgainst(Authority{Path: "p", AtBase: shrunk, OnDisk: disk}); err != nil || got != "" {
		t.Errorf("a shrink: %q, %v", got, err)
	}
	if got, err := GrownAgainst(Authority{Path: "p", AtBase: reader(nil), OnDisk: disk}); err != nil || got != "" {
		t.Errorf("no baseline at the base: %q, %v", got, err)
	}
}

func TestGrownAgainst_ReportsEachUnreadableSide(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	good := reader(map[string]string{"p": `{}`})
	bad := reader(map[string]string{"p": "["})
	failing := func(string) ([]byte, error) { return nil, boom }
	var syntax *json.SyntaxError
	if _, err := GrownAgainst(Authority{Path: "p", AtBase: failing, OnDisk: good}); !errors.Is(err, boom) {
		t.Errorf("a failing base read: %v", err)
	}
	if _, err := GrownAgainst(Authority{Path: "p", AtBase: bad, OnDisk: good}); !errors.As(err, &syntax) {
		t.Errorf("a broken base baseline: %v", err)
	}
	if _, err := GrownAgainst(Authority{Path: "p", AtBase: good, OnDisk: reader(nil)}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing disk baseline: %v", err)
	}
	if _, err := GrownAgainst(Authority{Path: "p", AtBase: good, OnDisk: bad}); !errors.As(err, &syntax) {
		t.Errorf("a broken disk baseline: %v", err)
	}
}
