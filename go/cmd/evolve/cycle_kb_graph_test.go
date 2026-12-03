package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/research"
)

const cycleKBDossier = `{"cycle":7,"goal":"g","final_verdict":"PASS","phases":[{"name":"build","verdict":"PASS"}],` +
	`"lessons":[{"id":"wired-lesson","pattern":"wired"},{"id":"sibling-lesson","pattern":"sibling"}]}`

func writeCycleKBDossier(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "knowledge-base", "cycles")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cycle-7.json"), []byte(cycleKBDossier), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readShadowLog(t *testing.T, path string) []research.ShadowRecord {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var out []research.ShadowRecord
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r research.ShadowRecord
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("decode %q: %v", sc.Text(), err)
		}
		out = append(out, r)
	}
	return out
}

func TestCycleKB_ShadowCandidateReachesLessonNeighboursThroughTheProjectGraph(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, `{"research":{"ranker":"shadow"}}`)
	writeCycleKBDossier(t, root)
	var stderr bytes.Buffer

	kb := cycleKB(root, &stderr)
	got, err := kb.Lookup(context.Background(), research.Query{FailureMode: "zephyr wiring"})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	if len(got) != 1 || got[0].ID != "wired-lesson" {
		t.Errorf("plan result = %+v, want the FileKB result [wired-lesson]", got)
	}
	recs := readShadowLog(t, filepath.Join(root, ".evolve", "kb-shadow.ndjson"))
	if len(recs) != 1 {
		t.Fatalf("shadow log has %d records, want 1", len(recs))
	}
	if !reflect.DeepEqual(recs[0].Current, []string{"wired-lesson"}) {
		t.Errorf("Current = %v, want [wired-lesson]", recs[0].Current)
	}
	if !reflect.DeepEqual(recs[0].Candidate, []string{"wired-lesson", "sibling-lesson"}) {
		t.Errorf("Candidate = %v, want the seed fused with its kbgraph neighbour [wired-lesson sibling-lesson]", recs[0].Candidate)
	}
	if stderr.Len() != 0 {
		t.Errorf("healthy graph stage wrote to stderr: %s", stderr.String())
	}
}

func TestCycleKB_ProjectGraphFailureWarnsAndFallsBackToFileKB(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, `{"research":{"ranker":"shadow"}}`)
	inbox := filepath.Join(root, ".evolve", "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "bad.json"), []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer

	kb := cycleKB(root, &stderr)

	if _, ok := kb.(*research.FileKB); !ok {
		t.Errorf("graph build failure built %T, want the *research.FileKB fallback", kb)
	}
	if !strings.Contains(strings.ToLower(stderr.String()), "graph") {
		t.Errorf("stderr = %q, want a WARN that names the graph", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".evolve", "kb-shadow.ndjson")); !os.IsNotExist(err) {
		t.Errorf("fallback wrote a shadow log (stat err = %v)", err)
	}
}

func TestCycleKB_DefaultStageDoesNotBuildTheGraph(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, "")
	inbox := filepath.Join(root, ".evolve", "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "bad.json"), []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer

	kb := cycleKB(root, &stderr)

	if _, ok := kb.(*research.FileKB); !ok || stderr.Len() != 0 {
		t.Errorf("default stage = (%T, stderr %q), want a silent *research.FileKB: the graph is a shadow-stage cost only", kb, stderr.String())
	}
}

type flipReportJSON struct {
	Baseline  research.RecallScore `json:"baseline"`
	Candidate research.RecallScore `json:"candidate"`
	Margin    research.FlipMargin  `json:"margin"`
	Flip      bool                 `json:"flip"`
}

func repoRootFromCmd(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

var realProjectGraph = sync.OnceValues(func() (research.NeighborSource, error) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		return nil, err
	}
	return buildProjectNeighborSource(root)
})

func firstGoldQueries(t *testing.T, root string, n int) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(defaultGoldRel)))
	if err != nil {
		t.Fatal(err)
	}
	var set map[string]json.RawMessage
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	var queries []json.RawMessage
	if err := json.Unmarshal(set["queries"], &queries); err != nil {
		t.Fatal(err)
	}
	set["queries"], err = json.Marshal(queries[:n])
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "gold.json")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runFlipOnTheRealProject(t *testing.T, root, goldPath string, asJSON bool) (rc int, out, errb *bytes.Buffer) {
	t.Helper()
	g, err := realProjectGraph()
	if err != nil {
		t.Fatalf("project graph: %v", err)
	}
	out, errb = &bytes.Buffer{}, &bytes.Buffer{}
	rc = execKBRecallFlipWith(root, goldPath, "", "", asJSON, func(string) (research.NeighborSource, error) { return g, nil }, out, errb)
	return rc, out, errb
}

func TestKBRecallFlip_ReportsTheRecordedMarginAndAMarginConsistentDecision(t *testing.T) {
	t.Parallel()
	rc, out, errb := runFlipOnTheRealProject(t, repoRootFromCmd(t), firstGoldQueries(t, repoRootFromCmd(t), 10), true)

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errb.String())
	}
	var rep flipReportJSON
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal %q: %v", out.String(), err)
	}
	if rep.Margin.Recall <= 0 || rep.Margin.MRR <= 0 {
		t.Errorf("margin = %+v, want the recorded positive margin from testdata/flip_margin.json", rep.Margin)
	}
	recorded, err := research.LoadFlipMargin(filepath.Join(repoRootFromCmd(t), "go", "internal", "research", "testdata", "flip_margin.json"))
	if err != nil || rep.Margin != recorded {
		t.Errorf("reported margin %+v differs from the recorded data %+v (%v)", rep.Margin, recorded, err)
	}
	if rep.Baseline.K != 5 || rep.Candidate.K != 5 || rep.Baseline.Queries != rep.Candidate.Queries || rep.Baseline.Queries == 0 {
		t.Errorf("scores = %+v / %+v, want recall@5 over one shared gold set", rep.Baseline, rep.Candidate)
	}
	if want := research.BeatsBaseline(rep.Baseline, rep.Candidate, rep.Margin); rep.Flip != want {
		t.Errorf("flip = %v, but BeatsBaseline over the reported scores and margin = %v", rep.Flip, want)
	}
}

func TestKBRecallFlip_TextOutputNamesTheDecision(t *testing.T) {
	t.Parallel()
	root := repoRootFromCmd(t)
	rc, out, errb := runFlipOnTheRealProject(t, root, firstGoldQueries(t, root, 3), false)

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errb.String())
	}
	for _, want := range []string{"flip:", "margin", "recall@5", "MRR"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("text output %q lacks %q", out.String(), want)
		}
	}
}

func TestKBRecallFlip_RefusesWithoutARecordedMargin(t *testing.T) {
	t.Parallel()
	root := repoRootFromCmd(t)
	var out, errb bytes.Buffer

	rc := runKB([]string{"recall", "flip", "--project-root", root, "--margin", filepath.Join(t.TempDir(), "absent.json")}, nil, &out, &errb)

	if rc != 1 || !strings.Contains(errb.String(), "margin") {
		t.Errorf("rc=%d stderr=%q, want rc 1 naming the margin", rc, errb.String())
	}
	if strings.Contains(out.String(), "flip:") {
		t.Errorf("a decision was printed without a recorded margin: %q", out.String())
	}
}

func TestKBUsage_NamesTheFlipVerb(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer

	rc := runKB([]string{"recall", "bogus"}, nil, &out, &errb)

	if rc != 10 || !strings.Contains(errb.String(), "recall flip") {
		t.Errorf("rc=%d stderr=%q, want rc 10 with the usage line `recall flip`", rc, errb.String())
	}
}
