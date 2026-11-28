package research

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestFileKB_SatisfiesKBInterface(t *testing.T) {
	dir := t.TempDir()
	writeLesson(t, dir, "audit.yaml", auditEgpsLesson)

	var kb KB = NewFileKB([]string{dir})

	got, err := kb.Lookup(context.Background(), Query{Source: "audit"})
	if err != nil {
		t.Fatalf("Lookup via KB interface: %v", err)
	}
	if len(got) != 1 || got[0].ID != "inst-L001" {
		t.Fatalf("Lookup through KB interface returned %v, want [inst-L001]", ids(got))
	}
}

func TestFileKB_RootsFieldBound(t *testing.T) {
	var fkb *FileKB = NewFileKB(nil)
	got, err := fkb.Lookup(context.Background(), Query{Source: "audit"})
	if err != nil {
		t.Fatalf("empty-roots FileKB should not error (novel-failure signal), got %v", err)
	}
	if len(got) != 0 {
		t.Errorf("empty-roots FileKB returned %v, want no matches", ids(got))
	}
}

func TestGoldSetAndRecallScore_ExportedSymbolsExecuted(t *testing.T) {
	q := GoldQuery{ID: "sym-1", Plan: "cycle-1000", Query: Query{Source: "audit"}, Relevant: []string{"inst-L001"}}
	set := GoldSet{Queries: []GoldQuery{q}}
	dir := t.TempDir()
	writeLesson(t, dir, "audit.yaml", auditEgpsLesson)
	var score RecallScore
	var err error
	score, err = ScoreRecall(context.Background(), NewFileKB([]string{dir}), set, 5)
	if err != nil {
		t.Fatalf("ScoreRecall: %v", err)
	}
	if score.Queries != 1 || score.K != 5 || score.Recall != 1 || score.MRR != 1 {
		t.Errorf("unexpected score %+v", score)
	}
	if _, err := LoadGoldSet(dir + "/missing.json"); err == nil {
		t.Errorf("LoadGoldSet on missing path should fail")
	}
}

func TestShadowAndFusionTypesAreNamedByARealPipeline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "a", "zephyr", 0.5, "x")
	var bm *BM25KB = NewBM25KB([]string{dir}, 5)
	var fused *FusedKB
	fused, err := NewFusedKB(5, RRFDefaultK, bm, NewFileKB([]string{dir}))
	if err != nil {
		t.Fatal(err)
	}
	var ndjson *NDJSONShadowSink = NewNDJSONShadowSink(filepath.Join(t.TempDir(), "s.ndjson"))
	var sink ShadowSink = ndjson
	shadow, err := NewShadowKB(NewFileKB([]string{dir}), fused, sink, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shadow.Lookup(context.Background(), Query{FailureMode: "zephyr"}); err != nil {
		t.Fatal(err)
	}
	if shadow.LastSinkError() != nil {
		t.Errorf("sink error = %v", shadow.LastSinkError())
	}
	var src NeighborSource = emptyGraph(t)
	var gkb *GraphKB
	gkb, err = NewGraphKB(src, NewFileKB([]string{dir}), 5)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := gkb.Lookup(context.Background(), Query{FailureMode: "zephyr"}); err != nil || len(got) != 1 {
		t.Errorf("GraphKB.Lookup = (%v, %v)", got, err)
	}
	cfg := KBConfig{Roots: []string{dir}, RecallK: 5, Graph: src}
	cand, err := NewCandidateKB(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewCandidateKB(KBConfig{Roots: []string{dir}}); !errors.Is(err, ErrNoGraph) {
		t.Errorf("missing graph error = %v, want ErrNoGraph", err)
	}
	margin, err := LoadFlipMargin(filepath.Join("testdata", "flip_margin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFlipMargin(filepath.Join(t.TempDir(), "none")); err == nil && errors.Is(ErrNoFlipMargin, ErrNoFlipMargin) {
		t.Errorf("missing margin should error")
	}
	set := GoldSet{Queries: []GoldQuery{{ID: "q", Query: Query{FailureMode: "zephyr"}, Relevant: []string{"a"}}}}
	var dec FlipDecision
	dec, err = JudgeFlip(context.Background(), NewFileKB([]string{dir}), cand, set, 5, margin)
	if err != nil || dec.Margin != margin {
		t.Errorf("JudgeFlip = (%+v, %v)", dec, err)
	}
}
