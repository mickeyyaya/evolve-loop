package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGuardsGreenOn_NeedsAGreenFinishedReceiptOfTheSameTreeAndSelection(t *testing.T) {
	t.Parallel()
	tree0, _ := NewTreeKey("tree0")
	other, _ := NewTreeKey("tree1")
	good := floorReceipt{Tier: tierPack, Tree: "tree0", Outcome: guardGreen, Selection: "sel", Tries: 1}
	cases := []struct {
		name    string
		receipt *floorReceipt
		tree    TreeKey
		sel     string
		want    bool
	}{
		{"green for tree0", &good, tree0, "sel", true},
		{"no receipt", nil, tree0, "sel", false},
		{"a stale tree", &good, other, "sel", false},
		{"an empty key on both sides", &floorReceipt{Outcome: guardGreen, Selection: "sel"}, TreeKey{}, "sel", false},
		{"an empty receipt key", &floorReceipt{Outcome: guardGreen, Selection: "sel"}, tree0, "sel", false},
		{"a zero key to match", &good, TreeKey{}, "sel", false},
		{"an unjudged receipt", &floorReceipt{Tree: "tree0", Outcome: guardUnjudged, Cause: causeDeadline, Selection: "sel"}, tree0, "sel", false},
		{"a red receipt", &floorReceipt{Tree: "tree0", Outcome: guardRed, Selection: "sel"}, tree0, "sel", false},
		{"a green receipt with a cause", &floorReceipt{Tree: "tree0", Outcome: guardGreen, Cause: causeNotRun, Selection: "sel"}, tree0, "sel", false},
		{"a narrow selection", &good, tree0, "narrow", false},
		{"an empty selection on both sides", &floorReceipt{Tree: "tree0", Outcome: guardGreen}, tree0, "", false},
	}
	for _, c := range cases {
		ws := t.TempDir()
		if c.receipt != nil {
			if err := writeFloorReceipt(ws, FloorPackReceiptFile, *c.receipt); err != nil {
				t.Fatal(err)
			}
		}
		if got := GuardsGreenOn(ws, c.tree, c.sel); got != c.want {
			t.Errorf("%s: GuardsGreenOn = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestGuardsGreenOn_AReceiptThatIsNotJSONOrNotThePackReceiptIsNoProof(t *testing.T) {
	t.Parallel()
	tree0, _ := NewTreeKey("tree0")
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, FloorPackReceiptFile), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if GuardsGreenOn(ws, tree0, "sel") {
		t.Error("a broken receipt is no proof")
	}
	other := t.TempDir()
	if err := writeFloorReceipt(other, FloorFastReceiptFile, floorReceipt{Tree: "tree0", Outcome: guardGreen, Selection: "sel"}); err != nil {
		t.Fatal(err)
	}
	if GuardsGreenOn(other, tree0, "sel") {
		t.Error("the fast receipt is not the pack receipt")
	}
}

func TestWriteFloorReceipt_AnEmptyWorkspaceWritesNothingAndAnUnwritableOneReports(t *testing.T) {
	t.Parallel()
	if err := writeFloorReceipt("", FloorPackReceiptFile, floorReceipt{}); err != nil {
		t.Fatalf("no workspace is not an error: %v", err)
	}
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeFloorReceipt(file, FloorPackReceiptFile, floorReceipt{}); err == nil {
		t.Error("a workspace that is a file cannot hold a receipt")
	}
}
