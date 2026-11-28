package gccmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
)

func TestRunGC_AppliesTheRunDirRetentionLadder(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.FakeGoCache(t)
	dirs := gctest.AgedRunDirs(t, projectRoot, 12)
	gctest.WritePolicy(t, projectRoot, `{"runs":{"delete_after_days":14}}`)
	oldest := dirs[10:]

	var stdout, stderr bytes.Buffer
	runGCWith([]string{"--dry-run", "--project-root", projectRoot}, nil, &stdout, &stderr)
	for _, d := range oldest {
		if !strings.Contains(stdout.String(), "WOULD-DELETE "+d) {
			t.Errorf("--dry-run does not preview deleting %s:\n%s\nstderr=%s", filepath.Base(d), stdout.String(), stderr.String())
		}
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("--dry-run deleted %s", filepath.Base(d))
		}
	}

	stdout.Reset()
	runGCWith([]string{"--project-root", projectRoot}, nil, &stdout, &stderr)
	for i, d := range dirs {
		_, err := os.Stat(d)
		if gone := os.IsNotExist(err); gone != (i >= 10) {
			t.Errorf("%s gone=%v, want %v: keep_full keeps the newest 10, delete_after_days takes the rest\n%s", filepath.Base(d), gone, i >= 10, stdout.String())
		}
	}
}

func TestRunGC_ARunDirRetentionCannotDeleteFailsTheRun(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.FakeGoCache(t)
	gctest.AgedRunDirs(t, projectRoot, 12)
	gctest.WritePolicy(t, projectRoot, `{"runs":{"delete_after_days":14}}`)
	runs := filepath.Join(projectRoot, ".evolve", "runs")
	if err := os.Chmod(runs, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(runs, 0o755) })

	var stdout, stderr bytes.Buffer
	rc := runGCWith([]string{"--project-root", projectRoot}, nil, &stdout, &stderr)

	if rc != 1 || !strings.Contains(stderr.String(), "run-dir retention partial") {
		t.Errorf("rc=%d stderr=%q: a deletion the retention step could not perform must fail the run", rc, stderr.String())
	}
}
