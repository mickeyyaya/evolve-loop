package incidentkb_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

func TestCheckRetroActions_DecoderAndEdgeBranches(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(incidentkb.RelDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeAndCheck := func(name, doc string, res incidentkb.Resolver) []string {
		doc = strings.ReplaceAll(doc, actionRetroID, name)
		p := filepath.Join(dir, name+".md")
		if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		probs, legacy, err := incidentkb.CheckWith(root, name, res)
		if err != nil || legacy {
			t.Fatalf("%s: CheckWith = (%v, %v, %v)", name, probs, legacy, err)
		}
		return probs
	}

	if probs := writeAndCheck("2026-11-29-bad-fm", "---\nschema: incident-retro/1\nnot-a-key-value\n---\n", incidentkb.Resolver{}); len(probs) == 0 {
		t.Error("expected frontmatter parse failure")
	}

	if probs := writeAndCheck("2026-11-29-bad-causes", "---\nschema: incident-retro/1\nid: 2026-11-29-bad-causes\ntitle: t\nwave: 1\nwindow: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\ntrigger: {kind: brake, step: A4, ev: src-01}\nstatus: actions-filed\nscope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\ncauses: bad\n---\n", incidentkb.Resolver{}); len(probs) == 0 {
		t.Error("expected causes decode failure")
	}

	noCausesKey := "---\nschema: incident-retro/1\nid: 2026-11-29-no-causes-key\ntitle: t\nwave: 1\nwindow: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\ntrigger: {kind: brake, step: A4, ev: src-01}\nstatus: actions-filed\nscope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\nactions: []\n---\n"
	if probs := writeAndCheck("2026-11-29-no-causes-key", noCausesKey, incidentkb.Resolver{}); len(probs) != 0 {
		t.Errorf("no causes key: got %v, want none", probs)
	}

	noActionsKey := strings.Replace(actionRetroDoc("actions-filed", ""), "actions: []\n", "", 1)
	if probs := writeAndCheck("2026-11-29-no-actions-key", noActionsKey, incidentkb.Resolver{}); !anyContains(probs, incidentkb.CodeWeakCause) {
		t.Errorf("missing actions key: got %v, want %s", probs, incidentkb.CodeWeakCause)
	}

	emptyBlockActions := strings.Replace(actionRetroDoc("actions-filed", ""), "actions: []\n", "actions:\n", 1)
	if probs := writeAndCheck("2026-11-29-empty-actions-block", emptyBlockActions, incidentkb.Resolver{}); !anyContains(probs, incidentkb.CodeWeakCause) {
		t.Errorf("empty actions block: got %v, want %s", probs, incidentkb.CodeWeakCause)
	}

	for name, actionsLine := range map[string]string{
		"2026-11-29-actions-not-seq":      "actions: not-a-seq\n",
		"2026-11-29-actions-item-not-map": "actions:\n  - not-a-map\n",
		"2026-11-29-actions-bad-field":    "actions:\n  - {id: [bad]}\n",
	} {
		doc := strings.Replace(actionRetroDoc("actions-filed", ""), "actions: []\n", actionsLine, 1)
		if probs := writeAndCheck(name, doc, incidentkb.Resolver{}); len(probs) == 0 {
			t.Errorf("%s: expected decode error", name)
		}
	}

	refutedDoc := strings.Replace(actionRetroDoc("actions-filed", ""), "status: hypothesis", "status: refuted", 1)
	if probs := writeAndCheck("2026-11-29-refuted-cause", refutedDoc, incidentkb.Resolver{}); len(probs) != 0 {
		t.Errorf("refuted cause with no action: got %v, want none", probs)
	}
}
