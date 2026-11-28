package research

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/kbgraph"
)

const graphCycleDossier = `{"cycle":7,"goal":"g","final_verdict":"PASS","phases":[{"name":"build","verdict":"PASS"}],` +
	`"lessons":[{"id":"seed-doc","pattern":"seed pattern"},{"id":"sibling-doc","pattern":"sibling pattern"}],` +
	`"defects":[{"id":"D1","severity":"HIGH","summary":"s"}]}`

func graphProject(t *testing.T) *kbgraph.Graph {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "knowledge-base", "cycles")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cycle-7.json"), []byte(graphCycleDossier), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := kbgraph.Build(root)
	if err != nil {
		t.Fatalf("kbgraph.Build: %v", err)
	}
	return g
}

func emptyGraph(t *testing.T) *kbgraph.Graph {
	t.Helper()
	g, err := kbgraph.Build(t.TempDir())
	if err != nil {
		t.Fatalf("kbgraph.Build: %v", err)
	}
	return g
}

func seedCorpus(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "seed-doc", "zephyr alpha", 0.5, "audit")
	return dir
}

var zephyrQuery = Query{FailureMode: "zephyr"}

func TestGraphKB_AddsLessonNeighboursOfTheSeedsAndNothingElse(t *testing.T) {
	dir := seedCorpus(t)
	kb, err := NewGraphKB(graphProject(t), NewFileKBWithRecall([]string{dir}, 5), 5)
	if err != nil {
		t.Fatalf("NewGraphKB: %v", err)
	}
	got, err := kb.Lookup(context.Background(), zephyrQuery)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if want := []string{"seed-doc", "sibling-doc"}; !reflect.DeepEqual(ids(got), want) {
		t.Fatalf("graph list = %v, want the seed then its lesson neighbour %v (cycle and defect nodes are not lessons)", ids(got), want)
	}
	if got[1].Pattern != "sibling pattern" {
		t.Errorf("neighbour Pattern = %q, want the graph node label", got[1].Pattern)
	}
}

func TestGraphKB_SeedAbsentFromGraphIsKeptWithoutNeighbours(t *testing.T) {
	dir := t.TempDir()
	writeBM25Lesson(t, dir, "lone-doc", "zephyr alpha", 0.5, "audit")
	kb, err := NewGraphKB(graphProject(t), NewFileKBWithRecall([]string{dir}, 5), 5)
	if err != nil {
		t.Fatal(err)
	}
	if got := rankedIDs(t, kb, zephyrQuery); !reflect.DeepEqual(got, []string{"lone-doc"}) {
		t.Errorf("list = %v, want [lone-doc]", got)
	}
}

func TestGraphKB_NeighbourThatIsAlsoASeedAppearsOnce(t *testing.T) {
	dir := seedCorpus(t)
	writeBM25Lesson(t, dir, "sibling-doc", "zephyr beta", 0.4, "audit")
	kb, err := NewGraphKB(graphProject(t), NewFileKBWithRecall([]string{dir}, 5), 5)
	if err != nil {
		t.Fatal(err)
	}
	got := rankedIDs(t, kb, zephyrQuery)
	seen := map[string]int{}
	for _, id := range got {
		seen[id]++
	}
	if seen["seed-doc"] != 1 || seen["sibling-doc"] != 1 || len(got) != 2 {
		t.Errorf("list = %v, want each lesson once", got)
	}
}

func TestGraphKB_CapsAtRecallKKeepingTheTopSeed(t *testing.T) {
	dir := seedCorpus(t)
	kb, err := NewGraphKB(graphProject(t), NewFileKBWithRecall([]string{dir}, 5), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := rankedIDs(t, kb, zephyrQuery); !reflect.DeepEqual(got, []string{"seed-doc"}) {
		t.Errorf("list = %v, want [seed-doc] at recallK 1", got)
	}
}

func TestGraphKB_RefusalsAndSeedErrors(t *testing.T) {
	g := graphProject(t)
	if _, err := NewGraphKB(nil, NewFileKBWithRecall(nil, 5), 5); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil graph: err = %v, want ErrNilSource", err)
	}
	if _, err := NewGraphKB(g, nil, 5); !errors.Is(err, ErrNilSource) {
		t.Errorf("nil seeds: err = %v, want ErrNilSource", err)
	}
	boom := errors.New("seed lookup down")
	kb, err := NewGraphKB(g, stubKB{err: boom}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kb.Lookup(context.Background(), zephyrQuery); !errors.Is(err, boom) {
		t.Errorf("Lookup err = %v, want the seed error wrapped", err)
	}
}

func TestNewKB_ShadowStageRequiresTheGraphSource(t *testing.T) {
	cfg := KBConfig{Roots: []string{seedCorpus(t)}, RecallK: 5, Stage: StageShadow, ShadowPath: filepath.Join(t.TempDir(), "s.ndjson")}
	if _, err := NewKB(cfg); !errors.Is(err, ErrNoGraph) {
		t.Errorf("shadow stage without a graph: err = %v, want ErrNoGraph", err)
	}
	cfg.Graph = emptyGraph(t)
	if _, err := NewKB(cfg); err != nil {
		t.Errorf("shadow stage with a graph: %v", err)
	}
}

func TestNewKB_ShadowCandidateFusesBM25WithTheKbgraphNeighbourList(t *testing.T) {
	dir := seedCorpus(t)
	path := filepath.Join(t.TempDir(), "kb-shadow.ndjson")
	kb, err := NewKB(KBConfig{Roots: []string{dir}, RecallK: 5, Stage: StageShadow, ShadowPath: path, Now: fixedClock, Graph: graphProject(t)})
	if err != nil {
		t.Fatalf("NewKB: %v", err)
	}

	plan := rankedIDs(t, kb, zephyrQuery)

	if want := rankedIDs(t, NewFileKBWithRecall([]string{dir}, 5), zephyrQuery); !reflect.DeepEqual(plan, want) {
		t.Errorf("plan result = %v, want the FileKB result %v", plan, want)
	}
	recs := readShadowRecords(t, path)
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	if want := []string{"seed-doc", "sibling-doc"}; !reflect.DeepEqual(recs[0].Candidate, want) {
		t.Errorf("recorded candidate = %v, want %v (only the kbgraph neighbour list reaches sibling-doc)", recs[0].Candidate, want)
	}
	if reflect.DeepEqual(recs[0].Current, recs[0].Candidate) {
		t.Errorf("current and candidate lists are equal %v: the shadow must show the graph effect", recs[0].Current)
	}
}

func TestNewCandidateKB_IsTheListTheShadowRecords(t *testing.T) {
	dir := seedCorpus(t)
	cfg := KBConfig{Roots: []string{dir}, RecallK: 5, Graph: graphProject(t)}
	cand, err := NewCandidateKB(cfg)
	if err != nil {
		t.Fatalf("NewCandidateKB: %v", err)
	}
	if got, want := rankedIDs(t, cand, zephyrQuery), []string{"seed-doc", "sibling-doc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("candidate = %v, want %v", got, want)
	}
	if _, err := NewCandidateKB(KBConfig{Roots: []string{dir}, RecallK: 5}); !errors.Is(err, ErrNoGraph) {
		t.Errorf("candidate without a graph: err = %v, want ErrNoGraph", err)
	}
}

func TestFlipMargin_LoadsFromRecordedData(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	got, err := LoadFlipMargin(write("ok.json", `{"recall":0.05,"mrr":0.04}`))
	if err != nil || got != (FlipMargin{Recall: 0.05, MRR: 0.04}) {
		t.Errorf("LoadFlipMargin = (%+v, %v), want {0.05 0.04}", got, err)
	}
	for name, body := range map[string]string{
		"empty.json":    `{}`,
		"zero.json":     `{"recall":0,"mrr":0.1}`,
		"negative.json": `{"recall":0.1,"mrr":-0.1}`,
	} {
		if _, err := LoadFlipMargin(write(name, body)); !errors.Is(err, ErrNoFlipMargin) {
			t.Errorf("%s: err = %v, want ErrNoFlipMargin", name, err)
		}
	}
	if _, err := LoadFlipMargin(write("bad.json", `{`)); err == nil {
		t.Error("malformed margin file: want an error")
	}
	if _, err := LoadFlipMargin(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("missing margin file: want an error")
	}
}

func TestFlipMargin_RepoRecordsAPositiveMargin(t *testing.T) {
	m, err := LoadFlipMargin(filepath.Join("testdata", "flip_margin.json"))
	if err != nil {
		t.Fatalf("recorded margin: %v", err)
	}
	if m.Recall <= 0 || m.MRR <= 0 {
		t.Errorf("recorded margin %+v, want both components positive", m)
	}
}

func TestJudgeFlip_AppliesTheMarginToBothGoldScores(t *testing.T) {
	set := GoldSet{Queries: []GoldQuery{{ID: "q1", Query: Query{FailureMode: "a"}, Relevant: []string{"x"}}}}
	baseline := stubKB{results: map[string][]string{"a": {}}}
	candidate := stubKB{results: map[string][]string{"a": {"x"}}}
	ctx := context.Background()

	win, err := JudgeFlip(ctx, baseline, candidate, set, 5, FlipMargin{Recall: 0.5, MRR: 0.5})
	if err != nil {
		t.Fatalf("JudgeFlip: %v", err)
	}
	if !win.Flip || win.Candidate.Recall != 1 || win.Baseline.Recall != 0 || win.Margin != (FlipMargin{Recall: 0.5, MRR: 0.5}) {
		t.Errorf("decision = %+v, want a flip carrying both scores and the margin", win)
	}
	short, err := JudgeFlip(ctx, baseline, candidate, set, 5, FlipMargin{Recall: 1.5, MRR: 0.5})
	if err != nil || short.Flip {
		t.Errorf("a gain of 1.0 under a recall margin of 1.5: (%+v, %v), want no flip", short, err)
	}
	tie, err := JudgeFlip(ctx, baseline, baseline, set, 5, FlipMargin{Recall: 0.1, MRR: 0.1})
	if err != nil || tie.Flip {
		t.Errorf("equal rankers: (%+v, %v), want no flip", tie, err)
	}
}

func TestJudgeFlip_PropagatesScoringErrorsAndRefusesNilRankers(t *testing.T) {
	set := GoldSet{Queries: []GoldQuery{{ID: "q1", Query: Query{FailureMode: "a"}, Relevant: []string{"x"}}}}
	boom := errors.New("candidate down")
	m := FlipMargin{Recall: 0.1, MRR: 0.1}
	if _, err := JudgeFlip(context.Background(), stubKB{}, stubKB{err: boom}, set, 5, m); !errors.Is(err, boom) {
		t.Errorf("candidate error: err = %v, want it wrapped", err)
	}
	if _, err := JudgeFlip(context.Background(), stubKB{err: boom}, stubKB{}, set, 5, m); !errors.Is(err, boom) {
		t.Errorf("baseline error: err = %v, want it wrapped", err)
	}
	if _, err := JudgeFlip(context.Background(), nil, stubKB{}, set, 5, m); err == nil {
		t.Error("nil baseline: want an error")
	}
}

func TestFlipDecision_JSONKeys(t *testing.T) {
	raw, err := json.Marshal(FlipDecision{Flip: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"baseline"`, `"candidate"`, `"margin"`, `"flip":true`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("FlipDecision JSON %s lacks %s", raw, key)
		}
	}
}
