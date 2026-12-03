package inboxmover

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
)

type countingLedger struct{ appends int }

func (c *countingLedger) AppendLifecycle(_ context.Context, _ ledger.LifecycleRecord) error {
	c.appends++
	return nil
}

func bb10Snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if entry.IsDir() {
			snap[rel] = "dir"
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		snap[rel] = string(body)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func bb10TreeChanges(before, after map[string]string) int {
	changes := 0
	for path, was := range before {
		if now, ok := after[path]; !ok || now != was {
			changes++
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			changes++
		}
	}
	return changes
}

func bb10GitShim(t *testing.T) (startsLog string) {
	t.Helper()
	dir := t.TempDir()
	startsLog = filepath.Join(dir, "starts.log")
	script := "#!/bin/sh\necho \"$@\" >> " + strconv.Quote(startsLog) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return startsLog
}

func bb10ProcessStarts(t *testing.T, startsLog string) int {
	t.Helper()
	body, err := os.ReadFile(startsLog)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(strings.Split(strings.TrimSpace(string(body)), "\n"))
}

func TestBB10ClaimCounterStaysWithinRecord(t *testing.T) {
	startsLog := bb10GitShim(t)
	root, inbox := seedInbox(t, "bb10-task")
	if err := os.WriteFile(filepath.Join(inbox, "bb10-task.json"), []byte(`{"id":"bb10-task","deps":["bb10-dep"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	consumed := filepath.Join(inbox, "consumed")
	if err := os.MkdirAll(consumed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(consumed, "bb10-dep.json"), []byte(`{"id":"bb10-dep"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	appender := &countingLedger{}
	opts := Options{ProjectRoot: root, Stderr: io.Discard, Ledger: appender}
	before := bb10Snapshot(t, inbox)

	if _, err := ClaimDispatchable(opts, "bb10-task", "7"); err != nil {
		t.Fatalf("ClaimDispatchable: %v", err)
	}

	after := bb10Snapshot(t, inbox)
	moved := filepath.Join("processing", "cycle-7", "bb10-task.json")
	if _, ok := after[moved]; !ok {
		t.Fatalf("the claim did not move the item to %s", moved)
	}
	units := map[string]int{
		"starts":  bb10ProcessStarts(t, startsLog),
		"changes": bb10TreeChanges(before, after),
		"appends": appender.appends,
	}
	for unit, got := range units {
		record := filepath.Join("testdata", "bb10-counter-"+unit+".json")
		if err := counterbudget.Check(record, got); err != nil {
			t.Errorf("claim %s: %v", unit, err)
		}
	}
}
