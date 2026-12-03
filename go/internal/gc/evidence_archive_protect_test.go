package gc

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/evidencex"
)

func TestApply_NeverDeletesTheEvidenceArchive(t *testing.T) {
	evolveDir := t.TempDir()
	archiveDir := filepath.Join(evolveDir, evidencex.ArchiveDirName)
	object := filepath.Join(archiveDir, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.gz")
	if err := os.MkdirAll(archiveDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(object, []byte("archived"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-400 * 24 * time.Hour)
	for _, p := range []string{object, archiveDir} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	for _, action := range []Action{ActionDelete, ActionArchive, ActionRotate} {
		err := Apply(evolveDir, Manifest{Items: []Item{
			{Path: archiveDir, Action: action, Rule: "x"},
			{Path: object, Action: action, Rule: "x"},
		}})
		if err == nil {
			t.Errorf("Apply with action %s must refuse the evidence archive", action)
		}
		for _, p := range []string{archiveDir, object} {
			if _, statErr := os.Stat(p); statErr != nil {
				t.Errorf("action %s: %s must survive: %v", action, p, statErr)
			}
		}
	}
}

func TestProtected_TheEvidenceArchiveAndItsObjects(t *testing.T) {
	evolveDir := t.TempDir()
	for _, p := range []string{
		filepath.Join(evolveDir, evidencex.ArchiveDirName),
		filepath.Join(evolveDir, evidencex.ArchiveDirName, "object.gz"),
	} {
		if !protected(evolveDir, p) {
			t.Errorf("%s must be protected", p)
		}
	}
	if protected(evolveDir, filepath.Join(evolveDir, "runs", "cycle-1")) {
		t.Error("a run directory stays collectable")
	}
}

func TestPlan_NeverListsTheEvidenceArchive(t *testing.T) {
	evolveDir := t.TempDir()
	archiveDir := filepath.Join(evolveDir, evidencex.ArchiveDirName)
	if err := os.MkdirAll(archiveDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archiveDir, "object.gz"), []byte("archived"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-400 * 24 * time.Hour)
	if err := os.Chtimes(archiveDir, old, old); err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(Options{EvolveDir: evolveDir, Runs: []RunDir{{Path: archiveDir, ModTime: old}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range plan.Items {
		if it.Path == archiveDir || filepath.Dir(it.Path) == archiveDir {
			t.Errorf("Plan listed %s for %s", it.Path, it.Action)
		}
	}
}
