package gccmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/diskfloor"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestX13Review_CLIFlagsFallbacksAndErrorPaths(t *testing.T) {
	root := x13CleanProject(t, `{"review":{"cache_counter_tolerance_pct":10}}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)

	for _, args := range [][]string{
		{"--unknown-flag"},
		{"unexpected-arg"},
		{"--wave", "0"},
	} {
		var out, errb bytes.Buffer
		rc := runGCWith(append([]string{"review"}, args...), nil, &out, &errb)
		if rc != exitUsage {
			t.Errorf("args %v: rc=%d, want %d (stderr=%s)", args, rc, exitUsage, errb.String())
		}
	}

	var out, errb bytes.Buffer
	rc := runGCReviewWith(nil, func() (string, error) { return "", errors.New("no cwd") }, filepath.Abs, &out, &errb, testDeps())
	if rc != exitOK || !strings.Contains(errb.String(), "cwd unreadable") {
		t.Errorf("unreadable cwd: rc=%d stderr=%q", rc, errb.String())
	}

	out.Reset()
	errb.Reset()
	rc = runGCReviewWith(nil, func() (string, error) { return root, nil }, filepath.Abs, &out, &errb, testDeps())
	if rc != exitOK {
		t.Errorf("default cwd project-root: rc=%d stderr=%q", rc, errb.String())
	}

	restoreCache := SetGoCacheDir(func(context.Context) (string, error) { return "", exec.ErrNotFound })
	out.Reset()
	errb.Reset()
	rc, _, errOut := x13Run(t, root, "--wave", "21")
	restoreCache()
	if rc != exitOK || errOut != "" {
		t.Errorf("no go toolchain on PATH: rc=%d stderr=%q", rc, errOut)
	}

	restoreCacheErr := SetGoCacheDir(func(context.Context) (string, error) { return "", errors.New("GOCACHE off") })
	rc, _, _ = x13Run(t, root, "--wave", "22")
	restoreCacheErr()
	if rc != exitOK {
		t.Errorf("go cache dir error should still exit 0, got %d", rc)
	}

	useTempRoot(t, root)
	if got := newGCRun(context.Background(), false, io.Discard, &errb, testDeps()).reviewDiskReadings(root, policy.Policy{}); len(got) != 1 {
		t.Errorf("same temp and project root should deduplicate disk rows, got %+v", got)
	}
	conflictPol := policy.Policy{Disk: &diskfloor.Policy{FloorGB: 1}, GC: &gcpolicy.Policy{DiskFloorGB: 5}}
	if got := newGCRun(context.Background(), false, io.Discard, &errb, testDeps()).reviewDiskReadings(root, conflictPol); len(got) != 1 || got[0].Unreadable == "" {
		t.Errorf("conflicting disk policy should return unreadable row, got %+v", got)
	}
}

func TestX13Review_RecordSignalInboxAndPolicyFailuresExitZero(t *testing.T) {
	root := x13CleanProject(t, `{"disk_floor_gb":1,"disk_warn_gb":20}`)
	x13StrayCache(t)
	x13Free(t, 500_000_000_000, nil)

	if err := os.MkdirAll(filepath.Join(root, ".evolve", "waves"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "waves", "wave-1.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "gc-reviews"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "signals.ndjson"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "inbox"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	rc, _, errOut := x13Run(t, root)
	if rc != exitOK {
		t.Fatalf("write/read errors should still exit 0, got %d (stderr=%s)", rc, errOut)
	}
	for _, want := range []string{"read wave history", "write record", "emit signal", "file inbox item"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr missing %q:\n%s", want, errOut)
		}
	}

	conflictRoot := x13CleanProject(t, `{"disk_floor_gb":5}`)
	gctest.WriteFile(t, filepath.Join(conflictRoot, ".evolve", "policy.json"), `{"disk":{"floor_gb":1},"gc":{"disk_floor_gb":5}}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)
	rc, _, errOut = x13Run(t, conflictRoot, "--wave", "31")
	if rc != exitOK || !strings.Contains(errOut, "conflicting disk floor") {
		t.Errorf("policy conflict: rc=%d stderr=%q", rc, errOut)
	}
	rec := x13Load(t, conflictRoot, 31)
	if rec.Verdict != gc.ReviewVerdictFAIL {
		t.Errorf("policy conflict record should FAIL, got %+v", rec)
	}

	inboxRoot := x13CleanProject(t, `{"review":{"cache_counter_tolerance_pct":10}}`)
	x13StrayCache(t)
	x13Free(t, 500_000_000_000, nil)
	rc, _, errOut = x13Run(t, inboxRoot, "--wave", "32")
	if rc != exitOK {
		t.Fatalf("inbox filing run failed: rc=%d stderr=%s", rc, errOut)
	}
	matches, err := filepath.Glob(filepath.Join(inboxRoot, ".evolve", "inbox", "*gc-review-gocache-wave-32.json"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected 1 filed inbox item for gocache/counter, got %v (err=%v)", matches, err)
	}
}
