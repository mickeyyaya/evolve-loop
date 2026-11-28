package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
)

func newGCDevHub(t *testing.T, policyJSON string) gctest.DevHubEnv {
	t.Helper()
	isolateGCHost(t)
	return gctest.NewDevHub(t, policyJSON, os.Getenv("PATH"))
}

func mustDevOptions(t *testing.T, root, evolve string, pol gc.Policy) gc.DevOptions {
	t.Helper()
	o, err := devWorktreeGCOptions(root, evolve, pol)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestRunDevWorktreeGC_PublishesThePlanAndNeverArchivesEvenUnderEnforce(t *testing.T) {
	h := newGCDevHub(t, `{"gc":{"mode":"enforce"}}`)
	gctest.FakeGhOnPath(t, os.Getenv("PATH"), `echo '[]'`)
	dir := h.AddDevAt("old-lane", 40)
	workspace := t.TempDir()

	var buf bytes.Buffer
	runGCHook(loopConfig{EvolveDir: h.Evolve, ProjectRoot: h.Runtime}, workspace, &buf)

	raw, err := os.ReadFile(filepath.Join(workspace, "dev-worktree-gc-manifest.json"))
	if err != nil {
		t.Fatalf("no dev worktree manifest published: %v (stderr=%q)", err, buf.String())
	}
	var m gc.DevManifest
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Items) != 1 || m.Items[0].Action != gc.DevActionArchive {
		t.Fatalf("manifest = %s (err %v), want one archive candidate", raw, err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("the in-loop hook removed %s although only evolve gc archives: %v", dir, err)
	}
	if !strings.Contains(buf.String(), "[gc] dev worktree shadow: 1 of 1 idle past the archive limit (only evolve gc archives them)") {
		t.Errorf("stderr lacks the shadow line: %q", buf.String())
	}
}

func TestRunDevWorktreeGC_QuietCasesAndFailures(t *testing.T) {
	var buf bytes.Buffer
	runDevWorktreeGC(loopConfig{}, t.TempDir(), gc.Policy{}, &buf)
	if buf.Len() != 0 {
		t.Errorf("an unset ProjectRoot wrote %q, want silence", buf.String())
	}

	projectRoot, evolveDir, workspace := gcWorktreeEnv(t, "")
	runDevWorktreeGC(loopConfig{EvolveDir: evolveDir, ProjectRoot: projectRoot}, workspace, gc.Policy{}, &buf)
	if buf.Len() != 0 {
		t.Errorf("a non-hub project wrote %q, want silence", buf.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, "dev-worktree-gc-manifest.json")); !os.IsNotExist(err) {
		t.Errorf("a non-hub project published a manifest (stat err %v)", err)
	}

	h := newGCDevHub(t, `{}`)
	gctest.FakeGhOnPath(t, os.Getenv("PATH"), `echo '[]'`)
	h.AddDevAt("old-lane", 40)
	if err := os.WriteFile(filepath.Join(h.Store.Dir, "HEAD"), []byte("garbage\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runDevWorktreeGC(loopConfig{EvolveDir: h.Evolve, ProjectRoot: h.Runtime}, t.TempDir(), gc.Policy{}, &buf)
	if !strings.Contains(buf.String(), "[gc] WARN: dev worktree plan failed") {
		t.Errorf("a corrupt hub: stderr=%q, want a plan-failure warning", buf.String())
	}
}

func TestRunDevWorktreeGC_AnUnwritableWorkspaceIsReportedByThePublisher(t *testing.T) {
	h := newGCDevHub(t, `{}`)
	gctest.FakeGhOnPath(t, os.Getenv("PATH"), `echo '[]'`)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	runDevWorktreeGC(loopConfig{EvolveDir: h.Evolve, ProjectRoot: h.Runtime}, filepath.Join(blocker, "ws"), gc.Policy{}, &buf)
	if !strings.Contains(buf.String(), "create workspace") || strings.Contains(buf.String(), "dev worktree shadow") {
		t.Errorf("stderr = %q, want the publish failure and no shadow line", buf.String())
	}
}

func TestDevWorktreeGCOptions_CarriesThePolicyTheCallerAndTheRealSeams(t *testing.T) {
	prev := processGetwd
	t.Cleanup(func() { processGetwd = prev })
	processGetwd = func() (string, error) { return "/the/caller", nil }
	o, err := devWorktreeGCOptions("/root", "/root/.evolve", gc.Policy{DevWorktrees: gc.DevWorktreesPolicy{ArchiveAfterDays: 9}})
	if err != nil {
		t.Fatal(err)
	}
	if o.ProjectRoot != "/root" || o.EvolveDir != "/root/.evolve" || o.Cwd != "/the/caller" || o.Policy.ArchiveAfterDays != 9 || o.Exec == nil || o.OpenPRs == nil {
		t.Errorf("options = %+v, want root, evolve dir, caller, policy, Exec and OpenPRs wired", o)
	}
}

func TestDevWorktreeGCOptions_AnUnreadableCallerDirectoryFailsClosed(t *testing.T) {
	prev := processGetwd
	t.Cleanup(func() { processGetwd = prev })
	processGetwd = func() (string, error) { return "", errors.New("getwd: no such file or directory") }
	if _, err := devWorktreeGCOptions("/root", "/root/.evolve", gc.Policy{}); err == nil || !strings.Contains(err.Error(), "caller's directory is unreadable") {
		t.Fatalf("err = %v, want the closed refusal", err)
	}

	h := newGCDevHub(t, `{}`)
	gctest.FakeGhOnPath(t, os.Getenv("PATH"), `echo '[]'`)
	h.AddDevAt("old-lane", 40)
	processGetwd = func() (string, error) { return "", errors.New("getwd: no such file or directory") }

	var hook bytes.Buffer
	workspace := t.TempDir()
	runDevWorktreeGC(loopConfig{EvolveDir: h.Evolve, ProjectRoot: h.Runtime}, workspace, gc.Policy{}, &hook)
	if !strings.Contains(hook.String(), "dev worktree sweep skipped") {
		t.Errorf("hook stderr = %q, want the skip warning", hook.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, "dev-worktree-gc-manifest.json")); !os.IsNotExist(err) {
		t.Errorf("the hook published a plan without knowing the caller's directory (stat err %v)", err)
	}
}

func TestRunGCHook_LogsEachDeletedBranchWithItsHeadUnderEnforce(t *testing.T) {
	projectRoot, evolveDir, workspace := gcWorktreeEnv(t, "enforce")
	head := strings.TrimSpace(gcGit(t, projectRoot, "rev-parse", gcOrphanBranch))
	var buf bytes.Buffer
	runGCHook(loopConfig{EvolveDir: evolveDir, ProjectRoot: projectRoot}, workspace, &buf)
	if !strings.Contains(buf.String(), "gc: deleted branch "+gcOrphanBranch+"@"+head) {
		t.Errorf("stderr lacks the branch@head line:\n%s", buf.String())
	}
}
