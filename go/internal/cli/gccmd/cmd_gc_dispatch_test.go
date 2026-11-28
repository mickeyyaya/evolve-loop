package gccmd

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

type fakeGCProcessHost = gctest.FakeProcessHost

func withGCProcessHost(t *testing.T, h *fakeGCProcessHost) {
	t.Helper()
	orig := InjectedProcessHost
	t.Cleanup(func() { InjectedProcessHost = orig })
	InjectedProcessHost = &ProcessHost{List: h.List, Signal: h.Signal, Sleep: h.Sleep, Alive: h.Alive}
}

func TestGCDispatchProcesses_DryRunListsAndSignalsNothing(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: gctest.DispatchTable(root, "claude")}
	withGCProcessHost(t, h)
	var stdout, stderr bytes.Buffer
	r := newGCRun(context.Background(), true, &stdout, &stderr, testDeps())

	failed := r.dispatchProcesses(root, 24)

	out := stdout.String()
	for _, want := range []string{"2 dispatch process(es) would be stopped", "WOULD-STOP pid=30469 rule=stale-dispatch", `WOULD-STOP pid=777 rule=log-tail comm="/usr/bin/tail" args=["tail" "-F" "` + root + `/.evolve/boundary-loop.log"]`} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	for _, foreign := range []string{"STOP pid=30470", "STOP pid=901", "STOP pid=902", "STOP pid=903"} {
		if strings.Contains(out, foreign) {
			t.Errorf("stdout names %s, a process without the proof:\n%s", foreign, out)
		}
	}
	if failed || len(h.Sent) != 0 {
		t.Errorf("failed=%v signals=%v, want a clean preview that signals nothing", failed, h.Sent)
	}
}

func TestGCDispatchProcesses_ApplyStopsOnlyTheProvenProcesses(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: gctest.DispatchTable(root, "claude")}
	withGCProcessHost(t, h)
	var stdout bytes.Buffer
	r := newGCRun(context.Background(), false, &stdout, io.Discard, testDeps())

	failed := r.dispatchProcesses(root, 24)

	if failed || len(h.Sent) != 2 || h.Sent[0] != 30469 || h.Sent[1] != 777 {
		t.Errorf("failed=%v signals=%v, want SIGTERM to 30469 and 777 only", failed, h.Sent)
	}
	if !strings.Contains(stdout.String(), "stopped 2 dispatch process(es)") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestGCDispatchProcesses_ReadsThePersistedTreeOfADeadDispatch(t *testing.T) {
	root := t.TempDir()
	gctest.ClosedOutCycleTree(t, root, 1700)
	table := gctest.DispatchTable(root, "claude")
	chrome := table[len(table)-1]
	orphan := proctree.Process{Pid: 904, Ppid: 1, Started: chrome.Started, Comm: "node", Env: map[string]string{ipcenv.DispatchIDKey: "01R/1700/build/p4242n1", gc.ProjectRootEnvKey: root}}
	table = append(table, orphan)
	if err := proctree.SaveTree(proctree.TreeDir(root), "01R/1835/build/p999n1", []proctree.Identity{chrome.Identity()}); err != nil {
		t.Fatal(err)
	}
	if err := proctree.SaveTree(proctree.TreeDir(root), "01R/1700/build/p4242n1", []proctree.Identity{orphan.Identity()}); err != nil {
		t.Fatal(err)
	}
	h := &fakeGCProcessHost{Table: table}
	withGCProcessHost(t, h)
	var stdout bytes.Buffer
	r := newGCRun(context.Background(), true, &stdout, io.Discard, testDeps())

	r.dispatchProcesses(root, 24)

	if !strings.Contains(stdout.String(), "WOULD-STOP pid=904 rule=stale-dispatch") {
		t.Errorf("stdout = %q, want the orphan in the persisted tree of the closed cycle", stdout.String())
	}
	if strings.Contains(stdout.String(), "STOP pid=903") {
		t.Errorf("stdout = %q: a shared helper is never stopped by persisted-tree membership alone", stdout.String())
	}
}

func TestReapDispatches_SignalsOnlyMatchingStaleDispatches(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: gctest.DispatchTable(root, "claude")}
	withGCProcessHost(t, h)
	var stderr bytes.Buffer

	rep := ReapDispatches(context.Background(), root, []string{"01R/1835/build/p999n1", "01R/1836/build/p4242n1"}, &stderr)

	if !slices.Equal(h.Sent, []int{30469}) {
		t.Errorf("signalled = %v, want [30469]", h.Sent)
	}
	if len(rep.Terminated) != 1 || len(rep.Errors) != 0 {
		t.Errorf("report = %+v, want 1 terminated and 0 errors", rep)
	}
}
