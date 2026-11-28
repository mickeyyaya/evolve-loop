package research

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/kbgraph"
)

func TestGraphKB_EmptyDuplicateSeedsDefaultRecallAndNeighbourCap(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "knowledge-base", "cycles")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	dossier := `{"cycle":7,"goal":"g","final_verdict":"PASS","phases":[{"name":"build","verdict":"PASS"}],` +
		`"lessons":[{"id":"seed-doc","pattern":"s"},{"id":"sib-a","pattern":"a"},{"id":"sib-b","pattern":"b"}]}`
	if err := os.WriteFile(filepath.Join(dir, "cycle-7.json"), []byte(dossier), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := kbgraph.Build(root)
	if err != nil {
		t.Fatal(err)
	}

	seeds := stubKB{results: map[string][]string{"m": {"", "seed-doc", "seed-doc"}}}
	kbZero, err := NewGraphKB(g, seeds, 0)
	if err != nil {
		t.Fatal(err)
	}
	gotAll := rankedIDs(t, kbZero, Query{FailureMode: "m"})
	if want := []string{"seed-doc", "sib-a", "sib-b"}; !reflect.DeepEqual(gotAll, want) {
		t.Errorf("recallK=0 list = %v, want %v", gotAll, want)
	}

	kbTwo, err := NewGraphKB(g, seeds, 2)
	if err != nil {
		t.Fatal(err)
	}
	gotTwo := rankedIDs(t, kbTwo, Query{FailureMode: "m"})
	if want := []string{"seed-doc", "sib-a"}; !reflect.DeepEqual(gotTwo, want) {
		t.Errorf("recallK=2 list = %v, want %v", gotTwo, want)
	}
}

func TestNewCandidateKB_NonPositiveRecallKDefaultsToFive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		writeBM25Lesson(t, dir, id, "zephyr alpha", 0.5, "audit")
	}
	cand, err := NewCandidateKB(KBConfig{Roots: []string{dir}, RecallK: 0, Graph: emptyGraph(t)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := cand.Lookup(context.Background(), Query{FailureMode: "zephyr"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != maxResults {
		t.Errorf("recallK=0 candidate returned %d, want %d", len(got), maxResults)
	}
}
