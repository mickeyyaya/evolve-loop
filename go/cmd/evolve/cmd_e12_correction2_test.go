package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func TestPrintFeedFrom_AnOpenFailureThatIsNotAMissingFileIsReturnedWithTheOffsetKept(t *testing.T) {
	t.Parallel()
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer

	next, err := printFeedFrom(&out, filepath.Join(blocker, "feed.ndjson"), 7)

	if err == nil {
		t.Fatal("want the open error returned")
	}
	if next != 7 {
		t.Errorf("offset %d, want 7 kept", next)
	}
	if out.Len() != 0 {
		t.Errorf("printed %q, want nothing", out.String())
	}
}

func TestWaveWatcherPoll_AnEventAlreadyPrintedIsNotPrintedAgain(t *testing.T) {
	t.Parallel()
	p, rec := rwResumedShipPlane(t)
	var stdout, stderr bytes.Buffer
	w := &waveWatcher{env: newWaveHarness().env(p.root), plane: rwPlaneDirs(p), cur: rec, prev: wave.Snapshot{LoopLive: true}, seen: map[string]bool{}, stdout: &stdout, stderr: &stderr}
	if _, err := w.poll(); err != nil {
		t.Fatal(err)
	}
	first := strings.Count(stdout.String(), "shipped")
	w.prev = wave.Snapshot{LoopLive: true}

	if _, err := w.poll(); err != nil {
		t.Fatal(err)
	}

	if first == 0 {
		t.Fatal("first poll printed no shipped line")
	}
	if got := strings.Count(stdout.String(), "shipped"); got != first {
		t.Errorf("shipped lines %d after the second poll, want %d: no duplicate", got, first)
	}
}
