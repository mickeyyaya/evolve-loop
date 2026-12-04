//go:build acs

package cycle2782

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	staleReadOnlyName  = "TestStaleReadOnly123456789"
	freshReadOnlyName  = "TestFreshReadOnly123456789"
	staleImmutableName = "TestStaleImmutable123456789"
	staleRemovableName = "TestStaleRemovable123456789"
	unrelatedName      = "unrelated-keep-me"
	ttlPolicy          = `{"gc":{"temp_ttl_hours":1}}`
)

var staleMtime = time.Unix(946684800, 0)

var (
	buildOnce sync.Once
	binary    string
	buildErr  string
)

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2782-bin-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		binary = filepath.Join(dir, "evolve")
		_, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", binary, "./cmd/evolve")
		if code != 0 {
			buildErr = "go build ./cmd/evolve exited " + strconv.Itoa(code) + ": " + stderr
		}
	})
	if buildErr != "" {
		t.Fatalf("RED: %s", buildErr)
	}
	return binary
}

type sweepFixture struct {
	project string
	tempDir string
}

func newSweepFixture(t *testing.T) sweepFixture {
	t.Helper()
	evolveBinary(t)
	root := t.TempDir()
	fx := sweepFixture{project: filepath.Join(root, "project"), tempDir: filepath.Join(root, "tmp")}
	for _, dir := range []string{filepath.Join(fx.project, ".evolve"), fx.tempDir, filepath.Join(root, "gocache")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fx.project, ".evolve", "policy.json"), []byte(ttlPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { makeTreeWritable(root) })
	t.Setenv("TMPDIR", fx.tempDir)
	t.Setenv("GOCACHE", filepath.Join(root, "gocache"))
	return fx
}

func makeTreeWritable(root string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(path, 0o755)
		}
		return nil
	})
}

func (fx sweepFixture) path(name string) string { return filepath.Join(fx.tempDir, name) }

func (fx sweepFixture) writeEntry(t *testing.T, name string, readOnly, stale bool) string {
	t.Helper()
	entry := fx.path(name)
	inner := filepath.Join(entry, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "leftover.txt"), []byte("leftover"), 0o644); err != nil {
		t.Fatal(err)
	}
	if readOnly {
		for _, dir := range []string{inner, entry} {
			if err := os.Chmod(dir, 0o555); err != nil {
				t.Fatal(err)
			}
		}
	}
	if stale {
		ageEntry(t, entry)
	}
	return entry
}

func ageEntry(t *testing.T, path string) {
	t.Helper()
	if err := os.Chtimes(path, staleMtime, staleMtime); err != nil {
		t.Fatal(err)
	}
}

func (fx sweepFixture) runGC(t *testing.T) (stdout, stderr string, code int) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), "gc", "--only", "cache", "--project-root", fx.project)
	if code < 0 {
		t.Fatalf("run evolve gc: %v", err)
	}
	return stdout, stderr, code
}

func warnLinesNaming(output, needle string) []string {
	var hits []string
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "WARN") && strings.Contains(line, needle) {
			hits = append(hits, line)
		}
	}
	return hits
}

func TestC2782_001_ReadOnlyStaleDirUnderTempRootIsRemoved(t *testing.T) {
	fx := newSweepFixture(t)
	staleReadOnly := fx.writeEntry(t, staleReadOnlyName, true, true)
	freshReadOnly := fx.writeEntry(t, freshReadOnlyName, true, false)
	unrelated := fx.path(unrelatedName)
	if err := os.WriteFile(unrelated, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	ageEntry(t, unrelated)

	stdout, stderr, code := fx.runGC(t)

	if code != 0 {
		t.Errorf("RED: evolve gc exited %d on a read-only stale leftover, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if acsassert.PathExists(staleReadOnly) {
		t.Errorf("RED: the read-only stale directory %s older than the age limit survived the sweep", staleReadOnly)
	}
	if !acsassert.PathExists(freshReadOnly) {
		t.Errorf("the read-only directory %s younger than the age limit was removed", freshReadOnly)
	}
	if !acsassert.PathExists(unrelated) {
		t.Errorf("the entry %s that matches no pipeline temp shape was removed", unrelated)
	}
}

func TestC2782_002_UnremovableEntryGivesWarnWithPathAndExitsZero(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("an entry that no chmod makes removable needs the darwin immutable flag")
	}
	fx := newSweepFixture(t)
	immutable := fx.writeEntry(t, staleImmutableName, false, false)
	pinned := filepath.Join(immutable, "inner", "leftover.txt")
	if _, stderr, code, err := acsassert.SubprocessOutput("chflags", "uchg", pinned); code != 0 {
		t.Fatalf("pin the leftover with the immutable flag: code=%d err=%v stderr=%s", code, err, stderr)
	}
	t.Cleanup(func() { acsassert.SubprocessOutput("chflags", "-R", "nouchg", fx.tempDir) })
	ageEntry(t, immutable)
	removable := fx.writeEntry(t, staleRemovableName, false, true)

	stdout, stderr, code := fx.runGC(t)

	if code != 0 {
		t.Errorf("RED: evolve gc exited %d on an entry it cannot remove, want 0\nstderr: %s", code, stderr)
	}
	if len(warnLinesNaming(stdout+"\n"+stderr, staleImmutableName)) == 0 {
		t.Errorf("RED: no WARN line names the entry %s that gc could not remove\nstdout: %s\nstderr: %s", immutable, stdout, stderr)
	}
	if len(warnLinesNaming(stdout+"\n"+stderr, fx.tempDir)) == 0 {
		t.Errorf("RED: no WARN line names the temp root path %s\nstderr: %s", fx.tempDir, stderr)
	}
	if strings.Contains(stderr, "temp error:") {
		t.Errorf("RED: a residual removal failure is still reported as an error, not a WARN\nstderr: %s", stderr)
	}
	if !acsassert.PathExists(immutable) {
		t.Errorf("the immutable entry %s vanished, so the fixture did not make it unremovable", immutable)
	}
	if acsassert.PathExists(removable) {
		t.Errorf("RED: the removable stale entry %s survived because a sibling entry failed", removable)
	}
}

func TestC2782_003_BoundaryGCNeverFailsOnATempSweepError(t *testing.T) {
	fx := newSweepFixture(t)
	fx.tempDir = filepath.Join(filepath.Dir(fx.tempDir), "missing-temp-root")
	t.Setenv("TMPDIR", fx.tempDir)

	stdout, stderr, code := fx.runGC(t)

	if code != 0 {
		t.Errorf("RED: evolve gc exited %d because the temp root %s cannot be read, want 0\nstdout: %s\nstderr: %s", code, fx.tempDir, stdout, stderr)
	}
	if len(warnLinesNaming(stdout+"\n"+stderr, fx.tempDir)) == 0 {
		t.Errorf("RED: no WARN line names the unreadable temp root %s\nstdout: %s\nstderr: %s", fx.tempDir, stdout, stderr)
	}
	if strings.Contains(stderr, "temp error:") {
		t.Errorf("RED: the temp sweep error is still reported as an error line\nstderr: %s", stderr)
	}
}
