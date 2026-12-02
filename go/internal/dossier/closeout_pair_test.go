package dossier

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPending_ReturnsTheCorpusPairAndItsSubjectWithoutTouchingThePlane(t *testing.T) {
	root := t.TempDir()
	if err := Write(pendingCloseout(), PendingDir(root), false); err != nil {
		t.Fatal(err)
	}

	pair, err := LoadPending(root, 7)

	paths, subject := CorpusPair(7)
	if err != nil || pair.Subject != subject || len(pair.Files) != 2 || pair.Files[0].Path != paths[0] || pair.Files[1].Path != paths[1] {
		t.Fatalf("LoadPending = %+v, %v; want the corpus pair %v under %q", pair, err, paths, subject)
	}
	onDisk, _ := os.ReadFile(filepath.Join(PendingDir(root), "cycle-7.json"))
	if !bytes.Equal(pair.Files[0].Data, onDisk) {
		t.Error("the json half is not the pending bytes")
	}
	if _, err := os.Stat(CyclesDir(root)); err == nil {
		t.Error("LoadPending wrote the corpus")
	}
}

func TestLoadPending_RefusesATamperedPair(t *testing.T) {
	root := t.TempDir()
	if err := Write(pendingCloseout(), PendingDir(root), false); err != nil {
		t.Fatal(err)
	}
	appendTo(t, filepath.Join(PendingDir(root), "cycle-7.md"), "\nplanted\n")

	if _, err := LoadPending(root, 7); err == nil {
		t.Fatal("LoadPending took a pair that Write did not render")
	}
}

func TestCloseoutPair_Named(t *testing.T) {
	root := t.TempDir()
	if err := Write(pendingCloseout(), PendingDir(root), false); err != nil {
		t.Fatal(err)
	}

	pair, err := LoadPending(root, 7)

	var files []CloseoutFile = pair.Files
	if err != nil || len(files) != 2 || files[0].Path == "" || len(files[0].Data) == 0 || len(files[1].Data) == 0 {
		t.Fatalf("CloseoutPair = %+v, %v; want two named files with their bytes", pair, err)
	}
	if got := (CloseoutPair{Subject: "s"}).Subject; got != "s" {
		t.Errorf("Subject = %q", got)
	}
}

func TestCloseoutFile_Named(t *testing.T) {
	f := CloseoutFile{Path: "p", Data: []byte("d")}
	if f.Path != "p" || string(f.Data) != "d" {
		t.Fatalf("CloseoutFile = %+v", f)
	}
}

func TestClearPending_RemovesBothHalves(t *testing.T) {
	root := t.TempDir()
	if err := Write(pendingCloseout(), PendingDir(root), false); err != nil {
		t.Fatal(err)
	}

	if err := ClearPending(root, 7); err != nil {
		t.Fatal(err)
	}

	if entries, _ := os.ReadDir(PendingDir(root)); len(entries) != 0 {
		t.Fatalf("pending files remain: %v", entries)
	}
}
