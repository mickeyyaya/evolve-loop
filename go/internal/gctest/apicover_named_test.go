package gctest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

type fatalSentinel struct{}

type tbRecorder struct {
	testing.TB
}

func (r *tbRecorder) Helper()           {}
func (r *tbRecorder) Fatal(args ...any) { panic(fatalSentinel{}) }

func TestFixtures_ExerciseEveryExport(t *testing.T) {
	if OrphanBranch == "" {
		t.Fatal("OrphanBranch is empty")
	}

	root := t.TempDir()
	written := filepath.Join(root, "sub", "note.txt")
	WriteFile(t, written, "hello")
	if _, err := os.Stat(written); err != nil {
		t.Fatalf("WriteFile missing: %v", err)
	}

	hookCalled := false
	binDir := IsolateHost(t, os.Getenv("PATH"), func(testing.TB) { hookCalled = true })
	if !hookCalled {
		t.Fatal("IsolateHost did not invoke hook")
	}
	if _, err := os.Stat(filepath.Join(binDir, "lsof")); err != nil {
		t.Fatalf("IsolateHost missing lsof: %v", err)
	}

	wRoot, wEvolve, wSpace := WorktreeEnv(t, "shadow", os.Getenv("PATH"))
	for _, p := range []string{wRoot, wEvolve, wSpace} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("WorktreeEnv missing %s: %v", p, err)
		}
	}
	if dirs := AgedRunDirs(t, wRoot, 2); len(dirs) != 2 {
		t.Fatalf("AgedRunDirs len = %d, want 2", len(dirs))
	}

	stale, fresh := FakeGoCache(t)
	for _, p := range []string{stale, fresh} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("FakeGoCache missing %s: %v", p, err)
		}
	}

	tcFile := TestCacheFile(t, wEvolve, "aa/item.json", 16, 2*time.Hour)
	if _, err := os.Stat(tcFile); err != nil {
		t.Fatalf("TestCacheFile missing: %v", err)
	}

	WritePolicy(t, root, `{"mode":"shadow"}`)
	if raw, err := os.ReadFile(filepath.Join(root, ".evolve", "policy.json")); err != nil || string(raw) != `{"gc":{"mode":"shadow"}}` {
		t.Fatalf("policy = %q err=%v", raw, err)
	}

	tree := ClosedOutCycleTree(t, root, 42)
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("ClosedOutCycleTree missing: %v", err)
	}

	if got := StaleLeaf(9); got != "cycle-feed01-9" {
		t.Fatalf("StaleLeaf(9) = %q", got)
	}
	StaleSeal(t, root, 9)
	if _, err := os.Stat(filepath.Join(root, "knowledge-base", "cycles", "cycle-9.json")); err != nil {
		t.Fatalf("StaleSeal missing: %v", err)
	}

	r, oldWT := AgedBindingsRoot(t)
	if _, ok, err := continuation.ReadRegistryEntry(r.Dir, "old-item"); err != nil || !ok {
		t.Fatalf("old-item binding missing: ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(oldWT); err != nil {
		t.Fatalf("oldWT missing: %v", err)
	}

	var hub DevHubEnv = NewDevHub(t, `{}`, os.Getenv("PATH"))
	if hub.Store == nil || hub.Root == "" || hub.Runtime == "" || hub.Evolve == "" {
		t.Fatalf("NewDevHub incomplete: %+v", hub)
	}
	opts := MustDevOptions(t, func() (gc.DevOptions, error) { return gc.DevOptions{ProjectRoot: hub.Root}, nil })
	if opts.ProjectRoot != hub.Root {
		t.Fatalf("MustDevOptions = %+v", opts)
	}
	devOld := hub.AddDevAt("old", 5)
	devNew := AddDevAt(t, hub.Store, hub.Root, "new", 0)
	for _, d := range []string{devOld, devNew} {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("dev worktree missing: %v", err)
		}
	}

	FakeGhOnPath(t, os.Getenv("PATH"), "echo ok")
	if _, err := exec.LookPath("gh"); err != nil {
		t.Fatalf("FakeGhOnPath did not install gh: %v", err)
	}

	table := DispatchTable(root, "agent-comm")
	if len(table) != 6 {
		t.Fatalf("DispatchTable len = %d, want 6", len(table))
	}

	host := &FakeProcessHost{Table: table}
	list, err := host.List(context.Background())
	if err != nil || len(list) != 7 || host.Lists != 1 {
		t.Fatalf("FakeProcessHost.List = len %d lists %d err %v", len(list), host.Lists, err)
	}
	_ = host.Signal(30469, syscall.SIGTERM)
	host.Sleep(0)
	if !host.Alive(4242) || host.Alive(99) || len(host.Sent) != 1 || host.Sleeps != 1 {
		t.Fatalf("FakeProcessHost methods failed: sent=%v sleeps=%d", host.Sent, host.Sleeps)
	}
	after, err := host.List(context.Background())
	if err != nil || len(after) != 1 || host.Lists != 2 {
		t.Fatalf("FakeProcessHost.List after signal = %v err %v", after, err)
	}
	var _ []proctree.Process = after

	rec := &tbRecorder{}
	panicked := false
	func() {
		defer func() {
			if p := recover(); p != nil {
				if _, ok := p.(fatalSentinel); !ok {
					panic(p)
				}
				panicked = true
			}
		}()
		must(rec, errors.New("boom"))
	}()
	if !panicked {
		t.Fatal("must did not call Fatal on error")
	}
}
