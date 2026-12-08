package incidentkb_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

func restartDoc(status, trigger, causeStatus, pr, classes string) string {
	proof := ""
	if causeStatus == "confirmed" {
		proof = "    proof:\n      kind: red-first\n      runs:\n        - {tree: abc1234, cmd: \"sh p.sh\", exit: 1, out_sha256: " + strings.Repeat("a", 64) + ", ev: src-02}\n"
	}
	return "---\nschema: incident-retro/1\nid: 2026-11-29-restart-fixture\ntitle: t\nwave: 1\n" +
		"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
		"trigger: {kind: " + trigger + ", step: A4, ev: src-01}\nstatus: " + status + "\nrecords: []\n" +
		"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\ncauses:\n  - id: C1\n    class: host\n    claim: c\n    status: " + causeStatus + "\n" + proof +
		"    ruled_out: [{alt: a, ev: src-02}]\nactions:\n  - {id: A1, cause: C1, tier: engineer, guard: TestX, pr: " + pr + ", state: done}\n" +
		"restart: {containment: false, countermeasure: false, monitor: false}\n" +
		"effectiveness: {classes: " + classes + ", unit: wave, checks: 3, results: []}\n---\n\n# body\n"
}

func prResolver(merged int) incidentkb.Resolver {
	return incidentkb.Resolver{PR: func(n int) bool { return n == merged }}
}

func TestRestartReading_HoldsOnlyWhenAllThreeHold(t *testing.T) {
	t.Parallel()
	all := incidentkb.RestartReading{Containment: true, Countermeasure: true, Monitor: true}
	if !all.Holds() || len(all.Failing()) != 0 {
		t.Fatalf("all three hold: Holds=%v Failing=%v", all.Holds(), all.Failing())
	}
	none := incidentkb.RestartReading{}
	if none.Holds() || strings.Join(none.Failing(), ",") != "containment,countermeasure,monitor" {
		t.Fatalf("none hold: Holds=%v Failing=%v", none.Holds(), none.Failing())
	}
	if got := (incidentkb.RestartReading{Containment: true, Monitor: true}).Failing(); len(got) != 1 || got[0] != "countermeasure" {
		t.Fatalf("Failing = %v, want [countermeasure]", got)
	}
}

func TestEvaluateRestartProof_ReadsCountermeasureAndMonitor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		doc  string
		want incidentkb.RestartReading
	}{
		{"proven merged monitored", restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), incidentkb.RestartReading{Countermeasure: true, Monitor: true}},
		{"no proof", restartDoc("actions-filed", "brake", "hypothesis", "7", "[host]"), incidentkb.RestartReading{Monitor: true}},
		{"unmerged fix", restartDoc("actions-filed", "brake", "confirmed", "8", "[host]"), incidentkb.RestartReading{Monitor: true}},
		{"no pr", restartDoc("actions-filed", "brake", "confirmed", "0", "[host]"), incidentkb.RestartReading{Monitor: true}},
		{"no monitor class", restartDoc("actions-filed", "brake", "confirmed", "7", "[]"), incidentkb.RestartReading{Countermeasure: true}},
		{"class of another cause", restartDoc("actions-filed", "brake", "confirmed", "7", "[other]"), incidentkb.RestartReading{Countermeasure: true}},
		{"only refuted causes", restartDoc("actions-filed", "brake", "refuted", "7", "[host]"), incidentkb.RestartReading{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := incidentkb.EvaluateRestartProof([]byte(c.doc), prResolver(7))
			if err != nil || got != c.want {
				t.Fatalf("got %+v err %v, want %+v", got, err, c.want)
			}
		})
	}
}

func TestEvaluateRestartProof_WithoutAPRResolverNothingIsMerged(t *testing.T) {
	t.Parallel()
	got, err := incidentkb.EvaluateRestartProof([]byte(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]")), incidentkb.Resolver{})
	if err != nil || got.Countermeasure {
		t.Fatalf("got %+v err %v, want no countermeasure", got, err)
	}
}

func TestEvaluateRestartProof_ABareRetroHasNeitherCountermeasureNorMonitor(t *testing.T) {
	t.Parallel()
	bare := "---\nschema: incident-retro/1\nid: 2026-11-29-restart-fixture\nstatus: actions-filed\n---\n"
	got, err := incidentkb.EvaluateRestartProof([]byte(bare), prResolver(7))
	if err != nil || got != (incidentkb.RestartReading{}) {
		t.Fatalf("got %+v err %v, want the zero reading", got, err)
	}
}

func TestEvaluateRestartProof_RefusesAMalformedRecord(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"no frontmatter close": "---\nschema: x\n",
		"causes not maps":      "---\nschema: incident-retro/1\ncauses: [x]\n---\n",
		"bad effectiveness":    strings.Replace(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), "effectiveness: {", "effectiveness: [", 1),
		"bad checks":           strings.Replace(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), "checks: 3", "checks: many", 1),
		"bad causes":           strings.Replace(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), "causes:\n  - id", "causes: nope\n  - id", 1),
		"bad classes":          strings.Replace(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), "classes: [host]", "classes: host", 1),
		"bad action list":      strings.Replace(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), "actions:\n  - {", "actions: nope\n  - {", 1),
		"bad action pr":        restartDoc("actions-filed", "brake", "confirmed", "soon", "[host]"),
	} {
		if _, err := incidentkb.EvaluateRestartProof([]byte(doc), prResolver(7)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestRecordRestart_WritesTheLineAndAdvancesOnlyWhenTheGatePassed(t *testing.T) {
	t.Parallel()
	doc := []byte(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"))
	reading := incidentkb.RestartReading{Containment: true, Countermeasure: true, Monitor: true}

	passed, err := incidentkb.RecordRestart(doc, reading, true)
	if err != nil || !strings.Contains(string(passed), "restart: {containment: true, countermeasure: true, monitor: true}") || !strings.Contains(string(passed), "\nstatus: restart-gated\n") {
		t.Fatalf("passed gate: %v\n%s", err, passed)
	}
	refused, err := incidentkb.RecordRestart(doc, incidentkb.RestartReading{Containment: true}, false)
	if err != nil || !strings.Contains(string(refused), "restart: {containment: true, countermeasure: false, monitor: false}") || !strings.Contains(string(refused), "\nstatus: actions-filed\n") {
		t.Fatalf("refused gate: %v\n%s", err, refused)
	}
	if !strings.HasSuffix(string(passed), "\n---\n\n# body\n") {
		t.Fatalf("the body must stay untouched:\n%s", passed)
	}
}

func TestRecordRestart_NeedsARestartLineAndFrontmatter(t *testing.T) {
	t.Parallel()
	noLine := strings.Replace(restartDoc("actions-filed", "brake", "confirmed", "7", "[host]"), "restart: {containment: false, countermeasure: false, monitor: false}\n", "", 1)
	if _, err := incidentkb.RecordRestart([]byte(noLine), incidentkb.RestartReading{}, false); !errors.Is(err, incidentkb.ErrRestartLine) {
		t.Fatalf("err = %v, want ErrRestartLine", err)
	}
	if _, err := incidentkb.RecordRestart([]byte("---\nstatus: x\n"), incidentkb.RestartReading{}, false); err == nil {
		t.Fatal("an unclosed frontmatter must fail")
	}
}

func TestOpenBrakeRetros_ListsOnlyBrakeRetrospectivesBeforeTheGate(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if ids, err := incidentkb.OpenBrakeRetros(root); err != nil || len(ids) != 0 {
		t.Fatalf("no incidents dir: %v %v", ids, err)
	}
	dir := filepath.Join(root, "docs", "incidents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(id, status, trigger string) {
		doc := strings.Replace(restartDoc(status, trigger, "confirmed", "7", "[host]"), "2026-11-29-restart-fixture", id, 1)
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("2026-11-01-open-brake", "actions-filed", "brake")
	write("2026-11-02-early-brake", "scoped", "brake")
	write("2026-11-03-gated-brake", "restart-gated", "brake")
	write("2026-11-04-closed-brake", "closed", "brake")
	write("2026-11-05-open-repeat", "actions-filed", "repeat")
	if err := os.WriteFile(filepath.Join(dir, "2026-11-07-plain-record.md"), []byte("---\nschema: incident-record/2\nid: 2026-11-07-plain-record\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-11-08-legacy.md"), []byte("no frontmatter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := incidentkb.OpenBrakeRetros(root)
	if err != nil || strings.Join(got, ",") != "2026-11-01-open-brake,2026-11-02-early-brake" {
		t.Fatalf("got %v err %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-11-06-broken.md"), []byte("---\nschema: incident-retro/1\nwave: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := incidentkb.OpenBrakeRetros(root); err == nil {
		t.Fatal("an unparsable retrospective must fail the listing")
	}
}

func TestAppendRestartOverride_WritesOneChainedRow(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "knowledge-base", "incidents", "x")
	for range 2 {
		if err := incidentkb.AppendRestartOverride(dir, "the operator accepts it", time.Date(2026, 12, 1, 3, 4, 5, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "timeline.ndjson")
	raw, err := os.ReadFile(path)
	if err != nil || strings.Count(string(raw), incidentkb.KindRestartOverride) != 2 || !strings.Contains(string(raw), "2026-12-01T03:04:05Z") {
		t.Fatalf("rows: %v\n%s", err, raw)
	}
	if err := incidentkb.VerifyRetroChain(path); err != nil {
		t.Fatalf("the chain must hold: %v", err)
	}
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := incidentkb.AppendRestartOverride(filepath.Join(blocker, "sub"), "x", time.Now()); err == nil {
		t.Fatal("an unwritable directory must fail")
	}
}
