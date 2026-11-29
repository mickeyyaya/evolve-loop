package clilint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestApicover_NamesEveryExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(path, []byte(`{"entries":[{"rule":"CD-04","verb":"loop-stop"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline, err := LoadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	var verb Verb = Verb{Name: "loop-stop", Summary: "Stop the loop"}
	var in Input = Input{
		Verbs:     []Verb{verb},
		Help:      "Run:\n  loop-stop  Stop the loop\n",
		Reference: "| [`loop-stop`](#loop-stop) |\n#### `loop-stop`\n",
		Baseline:  baseline,
	}
	var report Report = Lint(in)
	var finding Finding = report.Findings[0]
	var entry Entry = Entry{Rule: finding.Rule, Verb: finding.Verb}
	if entry != baseline[0] || !finding.Baselined || report.Failed() {
		t.Fatalf("finding %+v, report %+v", finding, report)
	}
	body, err := json.Marshal(report)
	if err != nil || len(body) == 0 {
		t.Fatalf("report does not marshal: %v", err)
	}
	if BaselineRel == "" || ReferenceRel == "" {
		t.Fatal("the relative paths of the baseline and the reference are empty")
	}
}
