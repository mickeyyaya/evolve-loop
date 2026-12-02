package testselect

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAppend_WritesOneJSONLinePerCallUnderThePlane(t *testing.T) {
	t.Parallel()
	plane := filepath.Join(t.TempDir(), "nested", ".evolve")
	first := Record{Stage: "shadow", Cycle: 3, Scope: ScopeScoped, Packages: []Package{{Path: "a", Reasons: []string{ReasonChanged}}}, Escapes: []Escape{{Package: "x", Tests: []string{"TestX"}}}, Unnamed: true, TailCut: true}
	second := Record{Stage: "shadow", Cycle: 4, Scope: ScopeSkipped, Whole: true, Cause: CauseGraph, Degraded: "boom"}

	file, err := Append(plane, first)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if _, err := Append(plane, second); err != nil {
		t.Fatalf("Append: %v", err)
	}

	if want := filepath.Join(plane, ArtifactName); file != want {
		t.Errorf("file = %q, want %q", file, want)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var got []Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line %q is not one record: %v", sc.Text(), err)
		}
		got = append(got, r)
	}
	if want := []Record{first, second}; !reflect.DeepEqual(got, want) {
		t.Errorf("records = %+v, want %+v", got, want)
	}
}

func TestRecord_NamesEachScopeAndEachCauseInItsJSONForm(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		rec  Record
		want string
	}{
		{Record{Stage: "shadow", Scope: ScopeFull, Whole: true, Cause: CauseDiff}, `{"stage":"shadow","cycle":0,"scope":"full","whole":true,"cause":"diff"}`},
		{Record{Stage: "shadow", Scope: ScopeSkipped, Whole: true, Cause: CauseBase}, `{"stage":"shadow","cycle":0,"scope":"skipped","whole":true,"cause":"base"}`},
		{Record{Stage: "shadow", Scope: ScopeScoped, Whole: true, Cause: CauseModule}, `{"stage":"shadow","cycle":0,"scope":"scoped","whole":true,"cause":"module"}`},
	} {
		raw, err := json.Marshal(tc.rec)
		if err != nil || string(raw) != tc.want {
			t.Errorf("record = %s (err %v), want %s", raw, err, tc.want)
		}
	}
}

func TestAppend_RefusesAnEmptyPlaneAndAPlaneThatIsAFile(t *testing.T) {
	t.Parallel()
	if _, err := Append("", Record{}); err == nil {
		t.Error("Append with no plane returned no error")
	}
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Append(blocker, Record{}); err == nil {
		t.Error("Append under a file returned no error")
	}
}

func TestAppend_ARecordWithNoOpenTargetReportsTheOpenError(t *testing.T) {
	t.Parallel()
	plane := t.TempDir()
	if err := os.Mkdir(filepath.Join(plane, ArtifactName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Append(plane, Record{}); err == nil {
		t.Error("Append onto a directory returned no error")
	}
}
