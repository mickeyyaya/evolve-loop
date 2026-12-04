package gc

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestReapPipelineTemp_RemovesOnlyStalePipelineArtifacts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.UTC)
	stale, fresh := now.Add(-30*time.Hour), now.Add(-time.Hour)
	entries := map[string]struct {
		mtime time.Time
		reap  bool
	}{
		"go-build1234567":                       {stale, true},
		"acs-cycle1515-bin-2718281828":          {stale, true},
		"acs1435-bin-1106288950":                {stale, true},
		"cycle1498-evolve-bin4242":              {stale, true},
		"TestRawFixturePattern_LosesRace99":     {stale, false},
		"release-pipeline-dryrun-81632.json":    {stale, true},
		"release-pipeline-dryrun-22.26.0.json":  {stale, true},
		"go-build7654321":                       {fresh, false},
		"com.apple.launchd.x":                   {stale, false},
		"tmpabc123":                             {stale, false},
		"go-buildcache":                         {stale, false},
		"acs":                                   {stale, false},
		"cyclone-notes":                         {stale, false},
		"release-pipeline-dryrun-notes.json.bk": {stale, false},
	}
	for name, e := range entries {
		p := filepath.Join(dir, name)
		writeFile(t, filepath.Join(p, "payload"), "0123456789")
		if err := os.Chtimes(p, e.mtime, e.mtime); err != nil {
			t.Fatal(err)
		}
	}

	rep := ReapPipelineTemp(dir, now.Add(-24*time.Hour), os.RemoveAll)

	if want := (TempReapReport{Entries: 6, Bytes: 60}); !reflect.DeepEqual(rep, want) {
		t.Errorf("report = %+v, want %+v", rep, want)
	}
	for name, e := range entries {
		_, err := os.Stat(filepath.Join(dir, name))
		if gone := os.IsNotExist(err); gone != e.reap {
			t.Errorf("%s: removed=%v, want %v", name, gone, e.reap)
		}
	}
}

func TestReapPipelineTemp_APreviewRemovesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "go-build1234567")
	writeFile(t, filepath.Join(p, "payload"), "0123456789")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}

	rep := ReapPipelineTemp(dir, time.Now().Add(-24*time.Hour), func(string) error { return nil })

	if rep.Entries != 1 {
		t.Errorf("preview counted %d entries, want 1", rep.Entries)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("preview removed %s", p)
	}
}

func TestReapPipelineTemp_RemovesReadOnlyNestedDirsAndSparesSymlinkTargets(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "outside-target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(target, 0o755) })

	now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.UTC)
	stale, fresh := now.Add(-30*time.Hour), now.Add(-time.Hour)

	roOuter := filepath.Join(dir, "TestReadOnlyOuter123456")
	roInner := filepath.Join(roOuter, "inner")
	writeFile(t, filepath.Join(roInner, "payload"), "0123456789")
	if err := os.Symlink(target, filepath.Join(roOuter, "link")); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{roInner, roOuter} {
		if err := os.Chmod(d, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d, 0o755) })
	}
	if err := os.Chtimes(roOuter, stale, stale); err != nil {
		t.Fatal(err)
	}

	opaqueOuter := filepath.Join(dir, "TestOpaqueOuter123456")
	opaqueInner := filepath.Join(opaqueOuter, "inner")
	writeFile(t, filepath.Join(opaqueInner, "payload"), "0123456789")
	for _, d := range []string{opaqueInner, opaqueOuter} {
		if err := os.Chmod(d, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d, 0o755) })
	}
	if err := os.Chtimes(opaqueOuter, stale, stale); err != nil {
		t.Fatal(err)
	}

	freshRO := filepath.Join(dir, "TestFreshReadOnly123456")
	writeFile(t, filepath.Join(freshRO, "payload"), "0123456789")
	if err := os.Chmod(freshRO, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(freshRO, 0o755) })
	if err := os.Chtimes(freshRO, fresh, fresh); err != nil {
		t.Fatal(err)
	}

	rep := ReapPipelineTemp(dir, now.Add(-24*time.Hour), os.RemoveAll)

	if rep.Entries != 2 || rep.Bytes < 20 || len(rep.Errors) != 0 {
		t.Errorf("report = %+v, want 2 entries, >= 20 bytes, no errors", rep)
	}
	for _, gone := range []string{roOuter, opaqueOuter} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("stale read-only dir %s survived: %v", gone, err)
		}
	}
	if _, err := os.Stat(freshRO); err != nil {
		t.Errorf("fresh read-only dir %s removed: %v", freshRO, err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("symlink target stat: %v", err)
	}
	if got := info.Mode().Perm(); got != fs.FileMode(0o555) {
		t.Errorf("symlink target mode = %o, want 555", got)
	}
}
