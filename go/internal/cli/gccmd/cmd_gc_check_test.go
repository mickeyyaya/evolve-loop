package gccmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

func TestRunGCCheck_CLIModesAndErrors(t *testing.T) {
	t.Setenv("GOCACHE", t.TempDir())
	hub := gittest.Fixture(t)
	hub.Write("README.md", "hub\n")
	hub.Git("add", "-A")
	hub.Git("commit", "-q", "-m", "init")
	origin := gittest.Bare(t)
	hub.Git("remote", "add", "origin", origin.Dir)
	hub.Git("push", "-q", "origin", "main")
	wt := filepath.Join(hub.Dir, ".evolve", "worktrees", "cycle-cli-1")
	hub.Git("worktree", "add", "-q", "-b", "cycle-cli-1", wt, "main")
	if err := os.WriteFile(filepath.Join(wt, "dirty.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rc := runGCWith([]string{"check", "--project-root", hub.Dir, "--json"}, nil, &stdout, &stderr)
	if rc != exitOK {
		t.Fatalf("json check rc=%d stderr=%s", rc, stderr.String())
	}
	var rep gc.CheckReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode report: %v\n%s", err, stdout.String())
	}
	if len(rep.Checks) != 6 || rep.Checks[0].Name != "worktrees" || len(rep.Checks[0].Items) != 1 || rep.Checks[1].Name != "temp" || rep.Checks[2].Name != "branches" || rep.Checks[3].Name != "rundirs" || rep.Checks[4].Name != "processes" || rep.Checks[5].Name != "gocache" {
		t.Fatalf("unexpected report: %+v", rep)
	}

	stdout.Reset()
	stderr.Reset()
	rc = runGCWith([]string{"check", "--project-root", hub.Dir}, nil, &stdout, &stderr)
	if rc != exitOK || !strings.Contains(stdout.String(), "check worktrees: 1 item(s)") || !strings.Contains(stdout.String(), "FLAG-DIRTY") {
		t.Fatalf("text check rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runGCWith([]string{"check", "--bogus"}, nil, &stdout, &stderr); rc != exitUsage || !strings.Contains(stderr.String(), "bogus") {
		t.Errorf("bad flag rc=%d stderr=%q", rc, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runGCWith([]string{"check", "extra"}, nil, &stdout, &stderr); rc != exitUsage || !strings.Contains(stderr.String(), "unexpected argument") {
		t.Errorf("extra arg rc=%d stderr=%q", rc, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	notRepo := t.TempDir()
	if rc := runGCWith([]string{"check", "--project-root", notRepo}, nil, &stdout, &stderr); rc != exitFailed || !strings.Contains(stderr.String(), "evolve gc check:") {
		t.Errorf("non-repo rc=%d stderr=%q", rc, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	fixtureCwd := func() (string, error) { return hub.Dir, nil }
	if rc := runGCCheckWith([]string{"--json"}, fixtureCwd, filepath.Abs, &stdout, &stderr, testDeps()); rc != exitOK {
		t.Errorf("cwd fallback rc=%d stderr=%q", rc, stderr.String())
	}
	var fallback gc.CheckReport
	if err := json.Unmarshal(stdout.Bytes(), &fallback); err != nil {
		t.Fatalf("decode cwd fallback report: %v\n%s", err, stdout.String())
	}
	if items := fallback.Checks[0].Items; len(items) != 1 || !strings.Contains(items[0].Subject, "cycle-cli-1") {
		t.Errorf("cwd fallback must report the fixture worktree, got %+v", items)
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runGCCheckWith([]string{"--json"}, func() (string, error) { return "", errors.New("no cwd") }, filepath.Abs, &stdout, &stderr, testDeps()); rc != exitFailed {
		t.Errorf("failing getwd rc=%d, want %d", rc, exitFailed)
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runGCCheckWith([]string{"--project-root", hub.Dir, "--json"}, os.Getwd, func(string) (string, error) { return "", errors.New("bad abs") }, &stdout, &stderr, testDeps()); rc != exitFailed {
		t.Errorf("failing abs rc=%d, want %d", rc, exitFailed)
	}
}

func TestGCRunGoCacheSource_AnUnresolvableCacheIsSkippedWithANotice(t *testing.T) {
	e2FakeGoOnPath(t, "sleep 5\necho /late\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stderr strings.Builder
	r := newGCRun(ctx, true, io.Discard, &stderr, Deps{})

	src := r.goCacheSource()

	if src.Dir != "" || src.Held != nil || !strings.Contains(stderr.String(), "go build cache check skipped") {
		t.Fatalf("src = %+v, stderr = %q, want an empty source and a skip notice", src, stderr.String())
	}
}
