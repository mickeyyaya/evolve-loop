package gctest

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

const OrphanBranch = "cycle-777"

func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

func WriteFile(tb testing.TB, path, body string) {
	tb.Helper()
	must(tb, os.MkdirAll(filepath.Dir(path), 0o755))
	must(tb, os.WriteFile(path, []byte(body), 0o644))
}

func IsolateHost(tb testing.TB, prevPath string, hooks ...func(testing.TB)) string {
	tb.Helper()
	for _, h := range hooks {
		h(tb)
	}
	tb.Setenv("TMUX_TMPDIR", tb.TempDir())
	tb.Setenv("GOCACHE", tb.TempDir())
	binDir := tb.TempDir()
	must(tb, os.WriteFile(filepath.Join(binDir, "lsof"), []byte("#!/bin/sh\nprintf 'p1\\nR0\\nn/\\n'\n"), 0o755))
	tb.Setenv("PATH", binDir+string(os.PathListSeparator)+prevPath)
	return binDir
}

func WorktreeEnv(tb testing.TB, mode, prevPath string, hooks ...func(testing.TB)) (projectRoot, evolveDir, workspace string) {
	tb.Helper()
	IsolateHost(tb, prevPath, hooks...)
	projectRoot = gittest.FromTemplate(tb.(*testing.T), "gctest-worktree", func(r *gittest.Repo) error {
		r.Git("init", "-q", "-b", "main")
		r.Write("seed.txt", "seed\n")
		r.Git("add", "seed.txt")
		r.Git("commit", "-m", "seed")
		r.Git("branch", OrphanBranch)
		return nil
	}).Dir
	workspace = tb.TempDir()
	evolveDir = filepath.Join(projectRoot, ".evolve")
	must(tb, os.MkdirAll(filepath.Join(evolveDir, "runs"), 0o755))
	pol := `{"gc":{"runs":{"keep_full":1,"delete_after_days":1}}}`
	if mode != "" {
		pol = `{"gc":{"mode":"` + mode + `","runs":{"keep_full":1,"delete_after_days":1}}}`
	}
	must(tb, os.WriteFile(filepath.Join(evolveDir, "policy.json"), []byte(pol), 0o644))
	return projectRoot, evolveDir, workspace
}

func AgedRunDirs(tb testing.TB, projectRoot string, n int) []string {
	tb.Helper()
	var dirs []string
	for i := 1; i <= n; i++ {
		dir := filepath.Join(projectRoot, ".evolve", "runs", fmt.Sprintf("cycle-%d", i))
		must(tb, os.MkdirAll(dir, 0o755))
		must(tb, os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{}`), 0o644))
		mtime := time.Now().Add(-time.Duration(20+i) * 24 * time.Hour)
		must(tb, os.Chtimes(dir, mtime, mtime))
		dirs = append(dirs, dir)
	}
	return dirs
}

func FakeGoCache(tb testing.TB) (stale, fresh string) {
	tb.Helper()
	dir := tb.TempDir()
	tb.Setenv("GOCACHE", dir)
	stale = filepath.Join(dir, "0a", "0a1b2c-d")
	fresh = filepath.Join(dir, "0b", "0b1b2c-d")
	for p, age := range map[string]time.Duration{stale: 30 * time.Hour, fresh: time.Hour} {
		must(tb, os.MkdirAll(filepath.Dir(p), 0o755))
		must(tb, os.WriteFile(p, []byte("cached output"), 0o644))
		mtime := time.Now().Add(-age)
		must(tb, os.Chtimes(p, mtime, mtime))
	}
	return stale, fresh
}

func TestCacheFile(tb testing.TB, evolveDir, rel string, size int, age time.Duration) string {
	tb.Helper()
	p := filepath.Join(evolveDir, "landing", "testcache", filepath.FromSlash(rel))
	must(tb, os.MkdirAll(filepath.Dir(p), 0o755))
	must(tb, os.WriteFile(p, bytes.Repeat([]byte("x"), size), 0o644))
	mtime := time.Now().Add(-age)
	must(tb, os.Chtimes(p, mtime, mtime))
	return p
}

func WritePolicy(tb testing.TB, projectRoot, gcBlock string) {
	tb.Helper()
	p := filepath.Join(projectRoot, ".evolve", "policy.json")
	must(tb, os.MkdirAll(filepath.Dir(p), 0o755))
	must(tb, os.WriteFile(p, []byte(`{"gc":`+gcBlock+`}`), 0o644))
}

func ClosedOutCycleTree(tb testing.TB, projectRoot string, cycle int) string {
	tb.Helper()
	tree := filepath.Join(projectRoot, ".evolve", "worktrees", "cycle-cd3ae73e-"+strconv.Itoa(cycle))
	must(tb, os.MkdirAll(tree, 0o755))
	must(tb, os.MkdirAll(dossier.CyclesDir(projectRoot), 0o755))
	name := filepath.Join(dossier.CyclesDir(projectRoot), "cycle-"+strconv.Itoa(cycle)+".json")
	must(tb, os.WriteFile(name, []byte(`{}`), 0o644))
	return tree
}

func StaleLeaf(n int) string {
	return fmt.Sprintf("cycle-feed01-%d", n)
}

func StaleSeal(tb testing.TB, root string, n int) {
	tb.Helper()
	dir := filepath.Join(root, "knowledge-base", "cycles")
	must(tb, os.MkdirAll(dir, 0o755))
	must(tb, os.WriteFile(filepath.Join(dir, fmt.Sprintf("cycle-%d.json", n)), []byte("{}\n"), 0o644))
}

func AgedBindingsRoot(tb testing.TB) (*gittest.Repo, string) {
	tb.Helper()
	r := gittest.Fixture(tb.(*testing.T))
	r.Git("commit", "-q", "--allow-empty", "-m", "base")
	oldWT := filepath.Join(r.Dir, ".evolve", "worktrees", StaleLeaf(1127))
	r.Git("worktree", "add", "-q", "-b", StaleLeaf(1127), oldWT, "main")
	StaleSeal(tb, r.Dir, 1127)
	for _, w := range []struct {
		scope string
		c     continuation.Continuation
	}{
		{"old-item", continuation.Continuation{Worktree: oldWT, Branch: StaleLeaf(1127), SnapshotSHA: "0ld", Cycle: 1127}},
		{"new-item", continuation.Continuation{Worktree: "/elsewhere/cycle-2040", SnapshotSHA: "n3w", Cycle: 2040}},
	} {
		must(tb, continuation.WriteRegistryEntry(r.Dir, w.scope, w.c))
	}
	inbox := filepath.Join(r.Dir, ".evolve", "inbox")
	must(tb, os.MkdirAll(inbox, 0o755))
	must(tb, os.WriteFile(filepath.Join(inbox, "old-item.json"), []byte(`{"id":"old-item","continuation":{"snapshot_sha":"0ld","cycle":1127}}`), 0o644))
	must(tb, os.WriteFile(filepath.Join(r.Dir, ".evolve", "state.json"), []byte(`{"lastCycleNumber":2052}`), 0o644))
	return r, oldWT
}

type DevHubEnv struct {
	tb      testing.TB
	Store   *gittest.Repo
	Root    string
	Runtime string
	Evolve  string
}

func NewDevHub(tb testing.TB, policyJSON, prevPath string, hooks ...func(testing.TB)) DevHubEnv {
	tb.Helper()
	IsolateHost(tb, prevPath, hooks...)
	tpl := gittest.FromTemplate(tb.(*testing.T), "gctest-devhub-store", func(r *gittest.Repo) error {
		r.Write("base.txt", "base\n")
		r.Git("add", "-A")
		r.Git("commit", "-q", "-m", "base")
		bare := filepath.Join(r.Dir, "store.git")
		r.CloneBare(".", bare)
		r.Git("-C", bare, "update-ref", "refs/remotes/origin/main", "main")
		return nil
	})
	root := filepath.Dir(tpl.Dir)
	storeDir := filepath.Join(root, "repo.git")
	must(tb, os.Rename(filepath.Join(tpl.Dir, "store.git"), storeDir))
	must(tb, os.RemoveAll(tpl.Dir))
	must(tb, os.Rename(storeDir, tpl.Dir))
	runtime := filepath.Join(root, "runtime")
	tpl.Git("worktree", "add", "-q", "--detach", runtime, "main")
	evolve := filepath.Join(runtime, ".evolve")
	must(tb, os.MkdirAll(evolve, 0o755))
	must(tb, os.WriteFile(filepath.Join(evolve, "policy.json"), []byte(policyJSON), 0o644))
	return DevHubEnv{tb: tb, Store: tpl, Root: root, Runtime: runtime, Evolve: evolve}
}

func (h DevHubEnv) AddDevAt(name string, ageDays int) string {
	h.tb.Helper()
	return AddDevAt(h.tb, h.Store, h.Root, name, ageDays)
}

func MustDevOptions(tb testing.TB, fn func() (gc.DevOptions, error)) gc.DevOptions {
	tb.Helper()
	o, err := fn()
	must(tb, err)
	return o
}

func AddDevAt(tb testing.TB, store *gittest.Repo, root, name string, ageDays int) string {
	tb.Helper()
	dir := filepath.Join(root, "dev", name)
	if ageDays > 0 {
		stamp := strconv.FormatInt(time.Now().Add(-time.Duration(ageDays)*24*time.Hour).Unix(), 10) + " +0000"
		tb.Setenv("GIT_COMMITTER_DATE", stamp)
		tb.Setenv("GIT_AUTHOR_DATE", stamp)
		defer func() {
			_ = os.Unsetenv("GIT_COMMITTER_DATE")
			_ = os.Unsetenv("GIT_AUTHOR_DATE")
		}()
	}
	store.Git("worktree", "add", "-q", "-b", "br-"+name, dir, "main")
	must(tb, os.WriteFile(filepath.Join(dir, name+".txt"), []byte(name+"\n"), 0o644))
	store.Git("-C", dir, "add", "-A")
	store.Git("-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "work "+name)
	return dir
}

func FakeGhOnPath(tb testing.TB, prevPath, script string) {
	tb.Helper()
	dir := tb.TempDir()
	must(tb, os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	tb.Setenv("PATH", dir+string(os.PathListSeparator)+prevPath)
}

func DispatchTable(root, agentComm string) []proctree.Process {
	old := time.Now().Add(-72 * time.Hour)
	return []proctree.Process{
		{Pid: 30469, Ppid: 1, Started: old, Comm: "node", Env: map[string]string{ipcenv.DispatchIDKey: "01R/1835/build/p999n1", gc.ProjectRootEnvKey: root}},
		{Pid: 30470, Ppid: 1, Started: old, Comm: "node", Env: map[string]string{ipcenv.DispatchIDKey: "01R/1836/build/p4242n1", gc.ProjectRootEnvKey: root}},
		{Pid: 777, Ppid: 1, Started: old, Comm: "/usr/bin/tail", Args: []string{"tail", "-F", root + "/.evolve/boundary-loop.log"}},
		{Pid: 901, Ppid: 1, Started: old, Comm: "Google Chrome Helper", Env: map[string]string{}},
		{Pid: 902, Ppid: 1, Started: old, Comm: agentComm, Env: map[string]string{gc.ProjectRootEnvKey: root}},
		{Pid: 903, Ppid: 1, Started: old, Comm: "Google Chrome", Env: map[string]string{ipcenv.DispatchIDKey: "01R/1835/build/p999n1", gc.ProjectRootEnvKey: root}},
	}
}

type FakeProcessHost struct {
	Table  []proctree.Process
	Lists  int
	Sent   []int
	Sleeps int
}

func (h *FakeProcessHost) List(context.Context) ([]proctree.Process, error) {
	h.Lists++
	self := proctree.Process{Pid: os.Getpid(), Ppid: os.Getppid()}
	if len(h.Sent) > 0 {
		return []proctree.Process{self}, nil
	}
	return append(slices.Clone(h.Table), self), nil
}

func (h *FakeProcessHost) Signal(pid int, _ syscall.Signal) error {
	h.Sent = append(h.Sent, pid)
	return nil
}

func (h *FakeProcessHost) Sleep(time.Duration) {
	h.Sleeps++
}

func (h *FakeProcessHost) Alive(pid int) bool { return pid == 4242 }
