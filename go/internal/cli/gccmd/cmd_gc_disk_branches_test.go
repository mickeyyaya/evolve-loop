package gccmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/diskfloor"
	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestDiskSignals_ATempDirThatIsTheProjectRootIsCheckedOnce(t *testing.T) {
	calls := 0
	prev := gcDiskFreeBytes
	gcDiskFreeBytes = func(string) (uint64, error) { calls++; return 1e9, nil }
	t.Cleanup(func() { gcDiskFreeBytes = prev })
	var stdout, stderr bytes.Buffer

	newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).diskSignals(testTempRoot, policy.Policy{})

	if calls != 1 || strings.Count(stderr.String(), "disk.floor_gb") != 1 {
		t.Errorf("free disk read %d time(s), stderr %q; want one check of the shared path", calls, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	conflictPol := policy.Policy{
		Disk: &diskfloor.Policy{FloorGB: 8},
		GC:   &gcpolicy.Policy{DiskFloorGB: 5},
	}
	newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).diskSignals(t.TempDir(), conflictPol)
	if !strings.Contains(stderr.String(), "WARN:") || !strings.Contains(stderr.String(), diskfloor.KeyFloorGB) || !strings.Contains(stderr.String(), diskfloor.OldKeyGCFloorGB) {
		t.Errorf("conflict stderr %q; want WARN naming %s and %s", stderr.String(), diskfloor.KeyFloorGB, diskfloor.OldKeyGCFloorGB)
	}
}

func TestDiskSignals_ReadsExactlyTheInjectedTempRootAndTheProjectRoot(t *testing.T) {
	tmp, project := t.TempDir(), t.TempDir()
	useTempRoot(t, tmp)
	var read []string
	prev := gcDiskFreeBytes
	gcDiskFreeBytes = func(p string) (uint64, error) { read = append(read, p); return 1e9, nil }
	t.Cleanup(func() { gcDiskFreeBytes = prev })

	newGCRun(context.Background(), true, io.Discard, io.Discard, testDeps()).diskSignals(project, policy.Policy{})

	if len(read) != 2 || read[0] != tmp || read[1] != project {
		t.Fatalf("free disk read %q; want exactly [%q %q]", read, tmp, project)
	}
	for _, p := range read {
		if p == os.TempDir() {
			t.Errorf("free disk read the host temp root %q", p)
		}
	}
}

func TestCacheScope_AnUnresolvableRootAndAFailedCacheStepEachExitOne(t *testing.T) {
	withDiskFree(t, 1e9, nil)
	var stdout, stderr bytes.Buffer
	r := newGCRun(context.Background(), true, &stdout, &stderr, testDeps())
	r.abs = func(string) (string, error) { return "", errors.New("no cwd") }
	if code := r.cacheScope("rel"); code != 1 || !strings.Contains(stderr.String(), "resolve --project-root: no cwd") {
		t.Errorf("unresolvable root: exit %d, stderr %q; want 1 and the named error", code, stderr.String())
	}

	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	stale, _ := gctest.FakeGoCache(t)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24}`)
	stdout.Reset()
	stderr.Reset()
	r = newGCRun(context.Background(), false, &stdout, &stderr, testDeps())
	r.remove = func(string) error { return errors.New("read-only cache") }
	if code := r.cacheScope(projectRoot); code != 1 || !strings.Contains(stderr.String(), "go build cache error") {
		t.Errorf("failed cache step: exit %d, stdout %q; want 1 and the cache error", code, stdout.String())
	}
	if _, err := os.Stat(stale); err != nil {
		t.Errorf("the stale entry is gone although remove failed: %v", err)
	}
}

func TestPipelineTemp_SparesAHeldArtifactAndNamesARemoveError(t *testing.T) {
	tmp := t.TempDir()
	useTempRoot(t, tmp)
	old := time.Now().Add(-48 * time.Hour)
	held, stuck := filepath.Join(tmp, "go-build123456"), filepath.Join(tmp, "go-build654321")
	for _, dir := range []string{held, stuck} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	r := newGCRun(context.Background(), false, &stdout, &stderr, testDeps())
	r.exec = func(_ context.Context, name, _ string, _, _ []string, _ io.Reader, out, _ io.Writer) (int, error) {
		if name == "lsof" {
			_, _ = io.WriteString(out, "p4242\nn"+held+"\n")
		}
		return 0, nil
	}
	r.removeAll = func(string) error { return errors.New("directory busy") }

	failed := r.pipelineTemp(1)

	if failed || !strings.Contains(stderr.String(), "evolve gc: WARN: temp sweep:") || !strings.Contains(stderr.String(), "directory busy") {
		t.Errorf("failed=%v stderr %q; want a warned sweep that does not fail and names the remove error", failed, stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 stale pipeline temp artifact(s) spared: a live process holds them") {
		t.Errorf("stdout %q does not name the spared artifact", stdout.String())
	}
	for _, dir := range []string{held, stuck} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was removed: %v", dir, err)
		}
	}
}
