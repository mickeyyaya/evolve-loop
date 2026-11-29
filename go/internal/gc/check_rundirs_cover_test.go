package gc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunDirCheck_NowAndPathResolution(t *testing.T) {
	fixedNow := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	runOld := filepath.Join(evolveDir, "runs", "cycle-10")
	runNew := filepath.Join(evolveDir, "runs", "cycle-11")
	for p, age := range map[string]time.Duration{
		runOld: 30 * 24 * time.Hour,
		runNew: 1 * time.Hour,
	} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "run.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := fixedNow.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(evolveDir, "continuation-registry.json"), []byte(`{"s":{"cycle":10}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	chk := runDirCheck{now: func() time.Time { return fixedNow }}
	pol := Policy{Runs: RunsPolicy{KeepFull: 1, DeleteAfterDays: 14}}

	for _, cc := range []CheckContext{
		{ProjectRoot: root, Policy: pol},
		{EvolveDir: evolveDir, Policy: pol},
	} {
		items, err := chk.Scan(context.Background(), cc)
		if err != nil {
			t.Fatalf("Scan(%+v): %v", cc, err)
		}
		bySubj := map[string]CheckItem{}
		for _, it := range items {
			bySubj[it.Subject] = it
		}
		if got := bySubj[runOld]; got.Action != "keep" || got.Rule != "runs.continuation_bound" {
			t.Errorf("runOld item = %+v, want keep by runs.continuation_bound", got)
		}
		if got := bySubj[runNew]; got.Action != "keep" || got.Rule != "runs.keep_full" {
			t.Errorf("runNew item = %+v, want keep by runs.keep_full", got)
		}
	}

	if _, err := chk.Scan(context.Background(), CheckContext{}); err == nil {
		t.Fatal("Scan with empty context succeeded, want error")
	}
	if err := chk.Apply(context.Background(), CheckContext{}); err == nil {
		t.Fatal("Apply with empty context succeeded, want error")
	}
}

func TestRunDirCheck_ScanAndApplyErrors(t *testing.T) {
	ctx := context.Background()
	chk := runDirCheck{}

	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(evolveDir, "cycle-state.json"), []byte("{torn"), 0o644); err != nil {
		t.Fatal(err)
	}
	cc := CheckContext{ProjectRoot: root, EvolveDir: evolveDir}
	if _, err := chk.Scan(ctx, cc); err == nil {
		t.Fatal("Scan succeeded with torn cycle-state.json")
	}
	if err := chk.Apply(ctx, cc); err == nil {
		t.Fatal("Apply succeeded with torn cycle-state.json")
	}
	if err := os.Remove(filepath.Join(evolveDir, "cycle-state.json")); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(evolveDir, "continuation-registry.json"), []byte("{torn"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := chk.Scan(ctx, cc); err == nil {
		t.Fatal("Scan succeeded with torn continuation-registry.json")
	}
	if err := chk.Apply(ctx, cc); err == nil {
		t.Fatal("Apply succeeded with torn continuation-registry.json")
	}
	if err := os.Remove(filepath.Join(evolveDir, "continuation-registry.json")); err != nil {
		t.Fatal(err)
	}

	archiveDir := filepath.Join(evolveDir, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	archiveRunsPath := filepath.Join(archiveDir, "runs")
	if err := os.WriteFile(archiveRunsPath, []byte("not-a-dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := chk.Scan(ctx, cc); err == nil {
		t.Fatal("Scan succeeded when archive/runs is a file")
	}
	if err := chk.Apply(ctx, cc); err == nil {
		t.Fatal("Apply succeeded when archive/runs is a file")
	}
	if err := os.Remove(archiveRunsPath); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(archiveRunsPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archiveRunsPath, "stray.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := chk.Scan(ctx, cc)
	if err != nil || len(items) != 0 {
		t.Fatalf("Scan with non-dir in archive/runs = %+v, %v; want empty nil", items, err)
	}
}

func TestRunDirCheck_PermissionErrorPaths(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-denied checks require non-root euid")
	}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	pol := Policy{Runs: RunsPolicy{KeepFull: 1, DeleteAfterDays: 1, ArchiveRetentionDays: 30}}

	evolveDir := filepath.Join(t.TempDir(), ".evolve")
	archiveRuns := filepath.Join(evolveDir, "archive", "runs")
	oldArch := filepath.Join(archiveRuns, "cycle-1")
	if err := os.MkdirAll(oldArch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldArch, "run.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := now.Add(-40 * 24 * time.Hour)
	if err := os.Chtimes(oldArch, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(archiveRuns, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(archiveRuns, 0o755) })
	items, err := scanArchivedRuns(evolveDir, pol, now)
	if err != nil || len(items) != 0 {
		t.Fatalf("scanArchivedRuns with unreadable dir entries = %+v, %v; want skipped nil", items, err)
	}

	if err := os.Chmod(archiveRuns, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(oldArch, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(oldArch, 0o755) })
	if err := os.Chmod(archiveRuns, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := applyArchivedRunsRetention(evolveDir, pol, now); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("applyArchivedRunsRetention on read-only archive = %v, want os.ErrPermission", err)
	}

	runsDir := filepath.Join(evolveDir, "runs")
	newRun := filepath.Join(runsDir, "cycle-3")
	oldRun := filepath.Join(runsDir, "cycle-2")
	for _, p := range []string{newRun, oldRun} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "run.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(oldRun, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(oldRun, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(oldRun, 0o755) })
	if err := os.Chmod(runsDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(runsDir, 0o755) })

	if err := os.Chmod(archiveRuns, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(oldArch, 0o755); err != nil {
		t.Fatal(err)
	}
	chk := runDirCheck{now: func() time.Time { return now }}
	if err := chk.Apply(context.Background(), CheckContext{EvolveDir: evolveDir, Policy: pol}); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("runDirCheck.Apply on read-only runs dir = %v, want os.ErrPermission", err)
	}
}
