package gc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

var seededRunFiles = map[string]string{
	"audit-fail-reason.json":     `{"phase":"audit","reasons":["EGPS red_count=1"]}`,
	"acs-verdict.json":           `{"results":[]}`,
	"continuation-manifest.json": `{"cycle":1677}`,
}

func TestSalvageLeaf_CarriesTheRunFilesOfTheCycleAndHashesThem(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	for name, want := range seededRunFiles {
		if got := readFile(t, filepath.Join(a.dir, name)); got != want {
			t.Errorf("leaf %s = %q, want %q", name, got, want)
		}
	}
	if _, err := verifyLeaf(a.dir); err != nil {
		t.Errorf("a leaf with run files must verify: %v", err)
	}
}

func TestRestoreRunFiles_RestoresTheFindingsIntoARunDirThatIsGone(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	dest := filepath.Join(t.TempDir(), "runs", "cycle-1700")

	names, err := RestoreRunFiles(a.o, 1677, dest)

	if err != nil || len(names) != len(seededRunFiles) {
		t.Fatalf("names=%v err=%v", names, err)
	}
	for name, want := range seededRunFiles {
		if got := readFile(t, filepath.Join(dest, name)); got != want {
			t.Errorf("restored %s = %q, want %q", name, got, want)
		}
	}
}

func TestRestoreRunFiles_KeepsAFileThatTheRunDirAlreadyHolds(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "audit-fail-reason.json"), "newer")

	if _, err := RestoreRunFiles(a.o, 1677, dest); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dest, "audit-fail-reason.json")); got != "newer" {
		t.Errorf("a restore overwrote a live file: %q", got)
	}
}

func TestRestoreRunFiles_RefusesATamperedLeafAndWritesNothing(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	writeFile(t, filepath.Join(a.dir, "audit-fail-reason.json"), "forged")
	dest := filepath.Join(t.TempDir(), "ws")

	if _, err := RestoreRunFiles(a.o, 1677, dest); err == nil {
		t.Fatal("a tampered leaf must refuse")
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("a refused restore wrote the run dir")
	}
}

func TestRestoreRunFiles_ReportsALeafWithNoRunFilesAndAMissingLeaf(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	a.rewrite(t, func(m *leafManifest) {
		for _, name := range runFileNames {
			delete(m.Files, name)
		}
	})
	if _, err := RestoreRunFiles(a.o, 1677, t.TempDir()); !errors.Is(err, ErrLeafNoRunFiles) {
		t.Errorf("err = %v, want ErrLeafNoRunFiles", err)
	}
	if _, err := RestoreRunFiles(a.o, 4242, t.TempDir()); err == nil {
		t.Error("a cycle with no leaf must fail")
	}
}

func TestRestoreRunFiles_ReportsAnUnwritableRunDir(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	blocker := filepath.Join(t.TempDir(), "file")
	writeFile(t, blocker, "x")
	if _, err := RestoreRunFiles(a.o, 1677, filepath.Join(blocker, "ws")); err == nil {
		t.Error("a run dir under a file must fail")
	}
}

func TestLeafAvailable(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	if !LeafAvailable(a.o, 1677) {
		t.Error("a verified leaf must be available")
	}
	if LeafAvailable(a.o, 4242) {
		t.Error("no leaf, not available")
	}
	writeFile(t, filepath.Join(a.dir, "refs.bundle"), "forged")
	if LeafAvailable(a.o, 1677) {
		t.Error("a tampered leaf is not available")
	}
}

func TestRestoreRunFile_ReportsAnUnreadableSourceAndAnUnwritableTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := restoreRunFile(filepath.Join(dir, "absent"), filepath.Join(dir, "out")); err == nil {
		t.Error("an absent source must fail")
	}
	writeFile(t, filepath.Join(dir, "src"), "x")
	if err := restoreRunFile(filepath.Join(dir, "src"), filepath.Join(dir, "no-dir", "out")); err == nil {
		t.Error("a target in an absent directory must fail")
	}
}

func TestRestoreRunFiles_ReportsAFileThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	dest := t.TempDir()
	if err := os.Mkdir(filepath.Join(dest, "acs-verdict.json.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dest, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dest, 0o755) })
	if _, err := RestoreRunFiles(a.o, 1677, dest); err == nil && os.Geteuid() != 0 {
		t.Error("a read-only run dir must fail")
	}
}

func TestCopyRunFiles_SkipsARunDirThatIsGone(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	leaf := t.TempDir()
	if err := a.o.copyRunFiles(leaf, 9999); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(leaf); err != nil || len(entries) != 0 {
		t.Errorf("entries=%v err=%v, want an empty leaf", entries, err)
	}
}

func TestCopyRunFiles_CopiesTheFilesThatFollowAMissingOne(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	runDir := filepath.Join(a.o.EvolveDir, "runs", "cycle-1677")
	if err := os.Remove(filepath.Join(runDir, "continuation-manifest.json")); err != nil {
		t.Fatal(err)
	}
	leaf := t.TempDir()
	if err := a.o.copyRunFiles(leaf, 1677); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"audit-fail-reason.json", "acs-verdict.json"} {
		if got := readFile(t, filepath.Join(leaf, name)); got != seededRunFiles[name] {
			t.Errorf("leaf %s = %q, want %q", name, got, seededRunFiles[name])
		}
	}
	if _, err := os.Stat(filepath.Join(leaf, "continuation-manifest.json")); err == nil {
		t.Error("a file that the run dir lacks must not appear in the leaf")
	}
}

func TestCopyRunFiles_ReportsAnUnwritableLeaf(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	if err := a.o.copyRunFiles(filepath.Join(t.TempDir(), "no-leaf"), 1677); err == nil {
		t.Error("a leaf dir that is absent must fail")
	}
}

func TestCopyRunFiles_ReportsAnUnreadableSource(t *testing.T) {
	t.Parallel()
	a := newArchived(t)
	src := filepath.Join(a.o.EvolveDir, "runs", "cycle-1677", "acs-verdict.json")
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.o.copyRunFiles(t.TempDir(), 1677); err == nil {
		t.Error("a directory where a run file belongs must fail")
	}
}
