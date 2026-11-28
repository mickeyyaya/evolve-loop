package gccmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func TestRunGC_DryRunLiveRunGuard(t *testing.T) {
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	root, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	runDir := filepath.Join(root, ".evolve", "runs", "cycle-1790")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runlease.Write(runDir, runlease.Lease{RunID: "01LIVE", OwnerPID: os.Getpid()}, time.Now()); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rc := runGCWith([]string{"--dry-run", "--project-root", root}, nil, &stdout, &stderr)
	if rc != exitOK {
		t.Fatalf("rc=%d, want %d\nstdout=%s\nstderr=%s", rc, exitOK, stdout.String(), stderr.String())
	}

	const wantLiveNotice = "evolve gc: 1 run(s) hold a live lease (cycle-1790), so the sweeps that stop processes (sessions, sockets, cycle and dispatch processes) wait for a wave boundary\n"
	if !strings.Contains(stderr.String(), wantLiveNotice) {
		t.Errorf("stderr = %q, want live lease notice %q", stderr.String(), wantLiveNotice)
	}

	out := stdout.String()
	for _, banned := range []string{
		"orphan session(s) would be reaped",
		"dead per-run socket(s) would be reaped",
		"finished-cycle orphan process(es) would be terminated",
		"dispatch process(es) would be stopped",
	} {
		if strings.Contains(out, banned) {
			t.Errorf("stdout contains process sweep line %q while a run holds a live lease:\n%s", banned, out)
		}
	}

	if _, err := os.Stat(filepath.Join(root, ".evolve", LeaseFile)); !os.IsNotExist(err) {
		t.Errorf("dry-run created %s: err=%v", LeaseFile, err)
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runGCWith([]string{"--dry-run", "--json", "--project-root", root}, nil, &stdout, &stderr); rc != exitOK {
		t.Fatalf("json rc=%d, want %d\nstderr=%s", rc, exitOK, stderr.String())
	}
	var got Result
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
	}
	if !got.DryRun || !slices.Equal(got.LiveRuns, []string{"cycle-1790"}) {
		t.Errorf("json result = %+v, want DryRun=true and LiveRuns=[cycle-1790]", got)
	}
}

func TestRunGC_RefusesWhenAnotherProcessHoldsTheGCLease(t *testing.T) {
	root, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	release, err := verifylock.AcquireAt(context.Background(), filepath.Join(root, ".evolve", LeaseFile), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	var stdout, stderr bytes.Buffer
	rc := runGCWith([]string{"--lease-wait", "10ms", "--project-root", root}, nil, &stdout, &stderr)
	if rc != exitRefused || !strings.Contains(stderr.String(), "another gc holds the gc lease") {
		t.Errorf("rc=%d stderr=%q, want exitRefused naming the gc lease", rc, stderr.String())
	}
}
