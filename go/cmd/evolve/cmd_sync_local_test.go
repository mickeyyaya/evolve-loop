package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func commitOnLocalMain(t *testing.T, hub gittest.LocalHub, message string) string {
	t.Helper()
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "--allow-empty", "-m", message)
	return hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
}

func assertNoRemoteCall(t *testing.T, guard *gittest.RemoteGuard, what string) {
	t.Helper()
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("%s ran remote commands at the local main source: %q", what, calls)
	}
}

func TestEachSyncReaderAtLocalRunsNoRemoteCommand(t *testing.T) {
	t.Run("sync-main reconciles nothing and keeps the plane", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		before := commitOnLocalMain(t, hub, "main moves on")
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())
		var stdout, stderr bytes.Buffer

		rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)

		if rc != 0 || !strings.Contains(stdout.String(), "the main source is local") {
			t.Fatalf("rc=%d stdout=%q stderr=%q; want 0 and the local-source note", rc, stdout.String(), stderr.String())
		}
		if after := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD"); after != before {
			t.Fatalf("sync-main moved the plane from %s to %s; the local main has nothing to merge", before, after)
		}
		assertNoRemoteCall(t, guard, "sync-main")
	})

	t.Run("sync-main at local commits and keeps a pending inbox stamp", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		item := filepath.Join(hub.Plane, ".evolve", "inbox", "a.json")
		if err := os.MkdirAll(filepath.Dir(item), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(item, []byte(`{"id":"a","title":"t"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		hub.Bare.Git("-C", hub.Plane, "add", ".evolve/inbox/a.json")
		hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "item a")
		if err := os.WriteFile(item, []byte(`{"id":"a","title":"t","route":"console-manual"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		before := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())
		var stdout, stderr bytes.Buffer

		rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)

		if rc != 0 || !strings.Contains(stdout.String(), "committed 1 inbox stamp(s) the loop wrote: .evolve/inbox/a.json") {
			t.Fatalf("rc=%d stdout=%q stderr=%q; want 0 and the committed stamp reported", rc, stdout.String(), stderr.String())
		}
		if after := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD"); after == before {
			t.Fatalf("HEAD stayed at %s; the stamp must be committed on the local main", before)
		}
		if status := hub.Bare.Git("-C", hub.Plane, "status", "--porcelain", "--untracked-files=no"); strings.TrimSpace(status) != "" {
			t.Fatalf("the tree is still dirty after the stamp commit: %q", status)
		}
		if committed := hub.Bare.Git("-C", hub.Plane, "show", "HEAD:.evolve/inbox/a.json"); !strings.Contains(committed, "console-manual") {
			t.Fatalf("the committed item %q lacks the stamp", committed)
		}
		assertNoRemoteCall(t, guard, "sync-main with a stamp")
	})

	t.Run("sync-main at local fails and says so when the stamp commit is refused", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		item := filepath.Join(hub.Plane, ".evolve", "inbox", "a.json")
		if err := os.MkdirAll(filepath.Dir(item), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(item, []byte(`{"id":"a","title":"t"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		hub.Bare.Git("-C", hub.Plane, "add", ".evolve/inbox/a.json")
		hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "item a")
		if err := os.WriteFile(item, []byte(`{"id":"a","title":"t","route":"console-manual"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		hooks := t.TempDir()
		if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		hub.Bare.Git("-C", hub.Plane, "config", "core.hooksPath", hooks)
		before := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
		var stdout, stderr bytes.Buffer

		rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)

		if rc != 1 || !strings.Contains(stderr.String(), "landing the loop's inbox stamps failed") || strings.Contains(stdout.String(), "the main source is local") {
			t.Fatalf("rc=%d stdout=%q stderr=%q; want rc 1, the landing failure and no success note", rc, stdout.String(), stderr.String())
		}
		if after := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD"); after != before {
			t.Fatalf("HEAD moved from %s to %s although the commit was refused", before, after)
		}
	})

	t.Run("sync-main fails and names the branch when HEAD does not resolve", func(t *testing.T) {
		root := gittest.Fixture(t).Dir
		var stdout, stderr bytes.Buffer

		rc := runSyncMain([]string{"--project-root", root}, nil, &stdout, &stderr)

		if rc != 1 || !strings.Contains(stderr.String(), "cannot resolve current branch") || stdout.Len() != 0 {
			t.Fatalf("rc=%d stdout=%q stderr=%q; want rc 1 and the branch failure on stderr", rc, stdout.String(), stderr.String())
		}
	})

	t.Run("sync-main json at local still prints the result", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())
		var stdout, stderr bytes.Buffer

		rc := runSyncMain([]string{"--json", "--project-root", hub.Plane}, nil, &stdout, &stderr)

		if rc != 0 || !strings.Contains(stdout.String(), `"branch":"main"`) {
			t.Fatalf("rc=%d stdout=%q stderr=%q; want 0 and the JSON result", rc, stdout.String(), stderr.String())
		}
		assertNoRemoteCall(t, guard, "sync-main --json")
	})

	t.Run("sync-main refuses a source that does not resolve and fetches nothing", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())
		var stdout, stderr bytes.Buffer

		rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)

		if rc == 0 || !strings.Contains(stderr.String(), "mainsource") {
			t.Fatalf("rc=%d stderr=%q; want a failure that names the resolver", rc, stderr.String())
		}
		assertNoRemoteCall(t, guard, "sync-main")
	})

	t.Run("boot refresh asks whether the head is on the local main", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		onMain := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
		hub.Bare.Git("-C", hub.Unit, "commit", "-q", "--allow-empty", "-m", "unshipped")
		ahead := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())

		shipped, err := defaultBootRefreshHeadShipped(hub.Unit, onMain)
		unshipped, err2 := defaultBootRefreshHeadShipped(hub.Unit, ahead)

		if err != nil || !shipped || err2 != nil || unshipped {
			t.Fatalf("shipped=%v err=%v, unshipped=%v err=%v; want the commit on main shipped and the commit past main not", shipped, err, unshipped, err2)
		}
		assertNoRemoteCall(t, guard, "boot refresh")
	})

	t.Run("boot refresh at a local hub with no origin remote still compares with the local main", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		hub.Bare.Git("remote", "remove", "origin")
		hub.Bare.Git("-C", hub.Unit, "commit", "-q", "--allow-empty", "-m", "unshipped")
		ahead := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")

		shipped, err := defaultBootRefreshHeadShipped(hub.Unit, ahead)

		if err != nil || shipped {
			t.Fatalf("shipped=%v err=%v; want a commit past the local main reported as not shipped, with or without an origin remote", shipped, err)
		}
	})

	t.Run("boot refresh refuses a source that does not resolve", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
		head := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")

		shipped, err := defaultBootRefreshHeadShipped(hub.Unit, head)

		if !errors.Is(err, mainsource.ErrMainSourceConflict) || shipped {
			t.Fatalf("shipped=%v err=%v; want the conflict error and never shipped", shipped, err)
		}
	})

	t.Run("the wave boundary sync plans against the local main", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		commitOnLocalMain(t, hub, "main moves on")
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())
		var warn bytes.Buffer

		synced, halt := syncMainFromOriginAtWaveBoundary(context.Background(), hub.Plane, &warn)

		if synced || halt != nil || strings.Contains(warn.String(), "WARN") {
			t.Fatalf("synced=%v halt=%v warn=%q; want a quiet boundary with nothing to sync", synced, halt, warn.String())
		}
		assertNoRemoteCall(t, guard, "the wave boundary sync")
	})

	t.Run("the wave boundary sync at a hub with no origin remote still halts on a source that does not resolve", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		hub.Bare.Git("remote", "remove", "origin")
		hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
		var warn bytes.Buffer

		synced, halt := syncMainFromOriginAtWaveBoundary(context.Background(), hub.Plane, &warn)

		if synced || !errors.Is(halt, mainsource.ErrMainSourceConflict) {
			t.Fatalf("synced=%v halt=%v; want a halt with the conflict of the resolver", synced, halt)
		}
	})

	t.Run("the wave boundary sync halts on a source that does not resolve", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
		guard := gittest.GuardRemote(t)
		t.Setenv("PATH", guard.Path())
		var warn bytes.Buffer

		synced, halt := syncMainFromOriginAtWaveBoundary(context.Background(), hub.Plane, &warn)

		if synced || !errors.Is(halt, mainsource.ErrMainSourceConflict) {
			t.Fatalf("synced=%v halt=%v; want a halt with the conflict of the resolver", synced, halt)
		}
		assertNoRemoteCall(t, guard, "the wave boundary sync")
	})
}
