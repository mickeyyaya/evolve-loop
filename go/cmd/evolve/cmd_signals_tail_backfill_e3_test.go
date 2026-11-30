package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func e3RunsDir(root string) string { return filepath.Join(paths.EvolveDirOf(root), "runs") }

func e3Mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSignalsTail_NewestStreamPicksTheHighestCanonicalCycleThatHasAStream(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	runs := e3RunsDir(root)
	appendTailEvents(t, root, 3, tailTestEvent(3, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome))
	appendTailEvents(t, root, 5, tailTestEvent(5, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome))
	e3Mkdir(t, filepath.Join(runs, "cycle-9"))
	e3Mkdir(t, filepath.Join(runs, "cycle-007", signalcenter.StreamFileName))
	e3Mkdir(t, filepath.Join(runs, "cycle-x"))
	if err := os.WriteFile(filepath.Join(runs, "cycle-12"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(runs)
	if err != nil {
		t.Fatal(err)
	}

	got := newestTailStream(runs, entries)

	if got != 5 {
		t.Errorf("newestTailStream = %d, want 5: cycle-9 has no stream, cycle-007 and cycle-x are not canonical, cycle-12 is a file", got)
	}
	if n := newestTailStream(runs, nil); n != 0 {
		t.Errorf("no entries = %d, want 0", n)
	}
}

func TestSignalsTail_NewestStreamOrderOfEntriesDoesNotMatter(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, c := range []int{8, 2, 11} {
		appendTailEvents(t, root, c, tailTestEvent(c, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome))
	}
	entries, err := os.ReadDir(e3RunsDir(root))
	if err != nil {
		t.Fatal(err)
	}
	reversed := make([]os.DirEntry, len(entries))
	for i, e := range entries {
		reversed[len(entries)-1-i] = e
	}
	if a, b := newestTailStream(e3RunsDir(root), entries), newestTailStream(e3RunsDir(root), reversed); a != 11 || b != 11 {
		t.Errorf("newest = %d / %d (reversed), want 11 both ways", a, b)
	}
}

func TestSignalsTail_WithNoLiveRunTailsTheNewestStreamOnce(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	old := tailTestEvent(3, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome)
	newest := tailTestEvent(5, "2026-10-05T10:00:01Z", signalcenter.KindPhaseOutcome)
	appendTailEvents(t, root, 3, old)
	appendTailEvents(t, root, 5, newest)
	for _, args := range [][]string{nil} {
		t.Run(strings.Join(append([]string{"args"}, args...), " "), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var stdout, stderr bytes.Buffer

			rc := runSignalsTail(ctx, args, tailEnv{ProjectRoot: root}, &stdout, &stderr)

			if rc != 0 || ctx.Err() != nil || stdout.String() != tailTestLine(newest) || stderr.Len() != 0 {
				t.Fatalf("rc=%d ctxErr=%v stdout=%q stderr=%q", rc, ctx.Err(), stdout.String(), stderr.String())
			}
		})
	}
}

func TestSignalsTail_WaveStopsWhenThereIsNothingToTail(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		setup  func(t *testing.T, root string)
		wantRC int
		want   string
	}{
		{"no runs dir", func(*testing.T, string) {}, 0, "signals tail: no signal streams under "},
		{"runs without streams", func(t *testing.T, root string) { e3Mkdir(t, filepath.Join(e3RunsDir(root), "cycle-4")) }, 0, "signals tail: no signal streams under "},
		{"runs is a file", func(t *testing.T, root string) {
			e3Mkdir(t, paths.EvolveDirOf(root))
			if err := os.WriteFile(e3RunsDir(root), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, 2, "signals tail: list "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.setup(t, root)
			var stdout, stderr bytes.Buffer

			rc := runSignalsTail(context.Background(), nil, tailEnv{ProjectRoot: root}, &stdout, &stderr)

			if rc != tc.wantRC || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), tc.want+e3RunsDir(root)) {
				t.Fatalf("rc=%d stdout=%q stderr=%q, want rc %d and %q", rc, stdout.String(), stderr.String(), tc.wantRC, tc.want)
			}
		})
	}
}

func TestSignalsTail_AStreamThatCannotBeReadExitsTwo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	e3Mkdir(t, filepath.Join(paths.RunWorkspace(root, 6), signalcenter.StreamFileName))
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "6"}, tailEnv{ProjectRoot: root}, &stdout, &stderr)

	if rc != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "signals tail: signalcenter: read stream ") {
		t.Fatalf("rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
}

func TestSignalsTail_MalformedLinesAreCountedAndSkipped(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	good := tailTestEvent(2, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome)
	appendTailEvents(t, root, 2, good)
	stream := filepath.Join(paths.RunWorkspace(root, 2), signalcenter.StreamFileName)
	f, err := os.OpenFile(stream, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{torn\nnot json either\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "2"}, tailEnv{ProjectRoot: root}, &stdout, &stderr)

	if rc != 0 || stdout.String() != tailTestLine(good) {
		t.Fatalf("rc=%d stdout=%q", rc, stdout.String())
	}
	if stderr.String() != "signals tail: skipped 2 malformed line(s) in "+stream+"\n" {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestSignalsTail_ASingleMalformedLineIsReported(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	appendTailEvents(t, root, 2, tailTestEvent(2, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome))
	stream := filepath.Join(paths.RunWorkspace(root, 2), signalcenter.StreamFileName)
	f, err := os.OpenFile(stream, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{torn\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "2"}, tailEnv{ProjectRoot: root}, &stdout, &stderr)

	if rc != 0 || stderr.String() != "signals tail: skipped 1 malformed line(s) in "+stream+"\n" {
		t.Fatalf("rc=%d stderr=%q", rc, stderr.String())
	}
}

func TestSignalsTail_AFailedWriteExitsTwoInBothFormats(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	appendTailEvents(t, root, 2, tailTestEvent(2, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome))
	for _, args := range [][]string{{"--cycle", "2"}, {"--cycle", "2", "--json"}} {
		var stderr bytes.Buffer

		rc := runSignalsTail(context.Background(), args, tailEnv{ProjectRoot: root}, e3FailingWriter{}, &stderr)

		if rc != 2 || stderr.String() != "signals tail: write: stdout closed\n" {
			t.Errorf("%v: rc=%d stderr=%q", args, rc, stderr.String())
		}
	}
}

func TestSignalsTail_AFilteredOutEventIsNeverWritten(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	appendTailEvents(t, root, 2, tailTestEvent(2, "2026-10-05T10:00:00Z", signalcenter.KindPhaseOutcome))
	var stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "2", "--kind", "cycle.sealed"}, tailEnv{ProjectRoot: root}, e3FailingWriter{}, &stderr)

	if rc != 0 || stderr.Len() != 0 {
		t.Fatalf("rc=%d stderr=%q: a filtered event reached the writer", rc, stderr.String())
	}
}
