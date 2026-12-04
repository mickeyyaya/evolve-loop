package incidentkb_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

func TestCheckV2_EdgeCasesAndZeroResolver(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	if probs := incidentkb.CheckV2(f.root, f.id, []byte("not frontmatter"), incidentkb.Resolver{}); len(probs) == 0 {
		t.Fatal("CheckV2 must reject invalid frontmatter")
	}
	put(t, f.root, "docs/incidents/"+f.id+".md", "not frontmatter")
	if probs, legacy, err := incidentkb.CheckWith(f.root, f.id, incidentkb.Resolver{}); err != nil || legacy || len(probs) == 0 {
		t.Fatalf("CheckWith invalid frontmatter = (%v, %v, %v)", probs, legacy, err)
	}

	docTilde := f.doc("```text\ngate stopped\n```", "~~~text\ngate stopped\n~~~")
	rendered, err := incidentkb.RenderFor(f.id, []byte(docTilde))
	if err != nil {
		t.Fatal(err)
	}
	if probs := incidentkb.CheckV2(f.root, f.id, rendered, incidentkb.Resolver{}); len(probs) != 0 {
		t.Fatalf("CheckV2 with zero Resolver and tilde fence failed: %v", probs)
	}

	badManifest := filepath.Join(f.root, "knowledge-base", "incidents", f.id, "manifest.json")
	if err := os.WriteFile(badManifest, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := byCode(incidentkb.CheckV2(f.root, f.id, rendered, resolvesEverything())); len(got[incidentkb.CodeNoBundle]) != 1 {
		t.Fatalf("corrupt manifest must emit %q once: %v", incidentkb.CodeNoBundle, got)
	}
}
