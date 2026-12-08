package gccmd

import (
	"bytes"
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

const (
	seatPipeFinishedLease = "01R/1700/build/p999n1"
	seatPipeLiveLease     = "01R/1800/build/p4242n1"
)

func seatPipeTable(root string) []proctree.Process {
	started := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	reader := func(pid, ppid int, comm, lease string) proctree.Process {
		env := map[string]string{gc.ProjectRootEnvKey: root}
		if lease != "" {
			env[ipcenv.DispatchIDKey] = lease
		}
		return proctree.Process{Pid: pid, Ppid: ppid, Started: started, Comm: comm, Args: []string{comm}, Env: env}
	}
	return []proctree.Process{
		reader(9101, 1, "cat", seatPipeFinishedLease),
		reader(9102, 1, "cat", seatPipeLiveLease),
		reader(9103, 1, "cat", ""),
		reader(9104, 1, "concat", seatPipeFinishedLease),
	}
}

func TestGCSeatPipeReaders_DryRunNamesTheOrphanCountsItAndSignalsNothing(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: seatPipeTable(root)}
	withGCProcessHost(t, h)
	var stdout, stderr bytes.Buffer
	r := newGCRun(context.Background(), true, &stdout, &stderr, testDeps())

	failed := r.seatPipeReaders(root)

	out := stdout.String()
	for _, want := range []string{"1 seat pipe reader(s) would be stopped", "WOULD-STOP pid=9101", "1 seat pipe reader(s) spared"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	for _, foreign := range []string{"STOP pid=9102", "STOP pid=9103", "STOP pid=9104"} {
		if strings.Contains(out, foreign) {
			t.Errorf("stdout names %s, a process without a finished seat lease:\n%s", foreign, out)
		}
	}
	if failed || len(h.Sent) != 0 {
		t.Errorf("failed=%v signals=%v, want a clean preview that signals nothing", failed, h.Sent)
	}
}

func TestGCSeatPipeReaders_ApplyStopsByPidOnlyTheFinishedLeaseOrphanAndPrintsTheCount(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: seatPipeTable(root)}
	withGCProcessHost(t, h)
	var stdout, stderr bytes.Buffer
	r := newGCRun(context.Background(), false, &stdout, &stderr, testDeps())

	failed := r.seatPipeReaders(root)

	if failed || !slices.Equal(h.Sent, []int{9101}) {
		t.Errorf("failed=%v signals=%v stderr=%s, want SIGTERM to 9101 only", failed, h.Sent, stderr.String())
	}
	if !strings.Contains(stdout.String(), "stopped 1 seat pipe reader(s)") {
		t.Errorf("stdout = %q, want the count of stopped readers", stdout.String())
	}
}

func TestGCSeatPipeReaders_NoReaderPrintsAZeroCount(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{}
	withGCProcessHost(t, h)
	var stdout bytes.Buffer
	r := newGCRun(context.Background(), false, &stdout, io.Discard, testDeps())

	if failed := r.seatPipeReaders(root); failed || len(h.Sent) != 0 {
		t.Errorf("failed=%v signals=%v, want a clean empty run", failed, h.Sent)
	}
	if !strings.Contains(stdout.String(), "stopped 0 seat pipe reader(s)") {
		t.Errorf("stdout = %q, want a zero count", stdout.String())
	}
}

func TestGCSeatPipeReaders_AListFailureFailsTheStepAndSignalsNothing(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: seatPipeTable(root)}
	withGCProcessHost(t, h)
	InjectedProcessHost.List = func(context.Context) ([]proctree.Process, error) { return nil, io.ErrUnexpectedEOF }
	var stderr bytes.Buffer
	r := newGCRun(context.Background(), false, io.Discard, &stderr, testDeps())

	if failed := r.seatPipeReaders(root); !failed || len(h.Sent) != 0 {
		t.Errorf("failed=%v signals=%v, want a failed step with no signal", failed, h.Sent)
	}
}

func TestRunGC_TheGCVerbRunsTheSeatPipeReaderSweepAndSparesALiveSeat(t *testing.T) {
	root, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	lockedRoot := paths.AbsoluteRoot("--project-root", root, func(string) {})
	h := &fakeGCProcessHost{Table: seatPipeTable(lockedRoot)}
	withGCProcessHost(t, h)

	var stdout, stderr bytes.Buffer
	if rc := runGCWith([]string{"--dry-run", "--project-root", root}, nil, &stdout, &stderr); rc != exitOK {
		t.Fatalf("dry-run rc=%d\nstdout=%s\nstderr=%s", rc, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 seat pipe reader(s) would be stopped") || !strings.Contains(stdout.String(), "WOULD-STOP pid=9101") {
		t.Errorf("the gc verb did not preview the seat pipe reader sweep:\n%s", stdout.String())
	}
	if len(h.Sent) != 0 {
		t.Errorf("dry-run signalled %v", h.Sent)
	}

	stdout.Reset()
	if rc := runGCWith([]string{"--project-root", root}, nil, &stdout, &stderr); rc != exitOK {
		t.Fatalf("apply rc=%d\nstdout=%s\nstderr=%s", rc, stdout.String(), stderr.String())
	}
	if slices.Contains(h.Sent, 9102) || slices.Contains(h.Sent, 9103) || slices.Contains(h.Sent, 9104) || !slices.Contains(h.Sent, 9101) {
		t.Errorf("signals = %v, want pid 9101 and never 9102, 9103 or 9104", h.Sent)
	}
	if !strings.Contains(stdout.String(), "stopped 1 seat pipe reader(s)") {
		t.Errorf("the gc verb printed no count of stopped readers:\n%s", stdout.String())
	}
}
