package recoveryretro

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPendingBases_ListsCompletePairsAndWarnsOnAHalfPair(t *testing.T) {
	r := planeWithPending(t)
	half := filepath.Join(PendingDir(r.Dir), "half.md")
	if err := os.WriteFile(half, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var log strings.Builder

	bases, err := PendingBases(r.Dir, &log)

	if err != nil || len(bases) != 1 || bases[0] != publishID || !strings.Contains(log.String(), "half") {
		t.Fatalf("PendingBases = %v, %v, %q", bases, err, log.String())
	}
}

func TestPendingBases_AMissingDirIsNothingAndAFileInItsPlaceIsAnError(t *testing.T) {
	root := t.TempDir()
	if bases, err := PendingBases(root, io.Discard); err != nil || len(bases) != 0 {
		t.Fatalf("missing dir = %v, %v", bases, err)
	}
	if err := os.MkdirAll(filepath.Dir(PendingDir(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(PendingDir(root), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := PendingBases(root, io.Discard); err == nil {
		t.Fatal("a file where the pending dir belongs returned no error")
	}
}

func TestLoadPending_NamesTheDocsPathsAndTheSubjectAndLeavesThePlaneAlone(t *testing.T) {
	r := planeWithPending(t)

	pair, err := LoadPending(r.Dir, publishID)

	if err != nil || pair.Subject != "retrospective: "+publishID || len(pair.Files) != 2 ||
		pair.Files[0].Path != DocsHome+"/"+publishID+".md" || pair.Files[1].Path != DocsHome+"/"+publishID+".yaml" {
		t.Fatalf("LoadPending = %+v, %v", pair, err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, DocsHome)); err == nil {
		t.Error("LoadPending wrote the docs home")
	}
	if _, err := LoadPending(r.Dir, "absent"); err == nil {
		t.Error("LoadPending of an absent pair returned no error")
	}
}

func TestClearPending_RemovesTheTwoHalves(t *testing.T) {
	r := planeWithPending(t)

	if err := ClearPending(r.Dir, publishID); err != nil {
		t.Fatal(err)
	}

	if entries, _ := os.ReadDir(PendingDir(r.Dir)); len(entries) != 0 {
		t.Fatalf("pending files remain: %v", entries)
	}
}
