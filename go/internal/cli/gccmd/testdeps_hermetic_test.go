package gccmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
)

func writeFakeGh(t *testing.T, dir, marker string) string {
	t.Helper()
	path := filepath.Join(dir, "gh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho ran >> '"+marker+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTestDeps_TheGCRoutesRefuseTheHostGhAndRunEveryOtherCommand(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "host-gh-ran")
	host := writeFakeGh(t, t.TempDir(), marker)
	other := writeFakeGh(t, t.TempDir(), filepath.Join(t.TempDir(), "other-gh-ran"))
	prev := hostGh
	hostGh = host
	t.Cleanup(func() { hostGh = prev })
	t.Setenv("PATH", filepath.Dir(host)+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	evolveDir := filepath.Join(dir, ".evolve")
	wt := testDeps().WorktreeGCOptions(dir, evolveDir, gc.WorktreesPolicy{}, io.Discard)
	dev, err := testDeps().DevWorktreeGCOptions(dir, evolveDir, gc.Policy{})
	if err != nil {
		t.Fatalf("DevWorktreeGCOptions: %v", err)
	}
	ctx := context.Background()
	refusedBefore := hostGhRefusals.Load()
	t.Cleanup(func() { hostGhRefusals.Store(refusedBefore) })
	gcRunExec := newGCRun(ctx, true, io.Discard, io.Discard, testDeps()).exec
	for route, run := range map[string]func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error){"worktrees": wt.Exec, "dev worktrees": dev.Exec, "gc run": gcRunExec} {
		for _, name := range []string{"gh", host} {
			if _, err := run(ctx, name, dir, []string{"pr", "list"}, nil, nil, io.Discard, io.Discard); !errors.Is(err, errRealGhInTest) {
				t.Errorf("%s route ran the host gh as %q with err %v, want errRealGhInTest", route, name, err)
			}
		}
		if code, err := run(ctx, other, dir, nil, nil, nil, io.Discard, io.Discard); err != nil || code != 0 {
			t.Errorf("%s route ran a test-made gh = %d, %v, want it to run", route, code, err)
		}
		if code, err := run(ctx, "git", dir, []string{"--version"}, nil, nil, io.Discard, io.Discard); err != nil || code != 0 {
			t.Errorf("%s route ran git = %d, %v, want the real git", route, code, err)
		}
	}
	_, openErr := dev.OpenPRs(ctx, dir)
	_, headsErr := dev.PRHeads(ctx, dir)
	_, mergedErr := dev.MergedPRs(ctx, dir)
	_, closedErr := dev.ClosedPRs(ctx, dir)
	for name, err := range map[string]error{"OpenPRs": openErr, "PRHeads": headsErr, "MergedPRs": mergedErr, "ClosedPRs": closedErr} {
		if !errors.Is(err, errRealGhInTest) || !errors.Is(err, gc.ErrPRLookupUnavailable) {
			t.Errorf("%s err = %v, want errRealGhInTest wrapped as gc.ErrPRLookupUnavailable", name, err)
		}
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the host gh ran (marker %s: %v), want no route to run it", marker, err)
	}
	if refused := hostGhRefusals.Load() - refusedBefore; refused != 10 {
		t.Errorf("the guard counted %d refusals of the host gh, want 10 (3 routes x 2 names + 4 lookups)", refused)
	}
}
