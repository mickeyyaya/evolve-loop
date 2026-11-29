package gc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type processTestFixture struct {
	root   string
	closed string
	live   string
	now    time.Time
}

func newProcessTestFixture(t *testing.T) processTestFixture {
	t.Helper()
	root := t.TempDir()
	base := filepath.Join(root, ".evolve", "worktrees")
	closed := filepath.Join(base, "cycle-cd3ae73e-901")
	live := filepath.Join(base, "cycle-cd3ae73e-902")
	for _, d := range []string{filepath.Join(closed, "go"), live} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dossier.CyclesDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dossier.CyclesDir(root), "cycle-901.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return processTestFixture{
		root:   root,
		closed: closed,
		live:   live,
		now:    time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC),
	}
}

func (f processTestFixture) worktreeOptions(listing string, execErr error) WorktreeOptions {
	return WorktreeOptions{
		ProjectRoot:  f.root,
		EvolveDir:    filepath.Join(f.root, ".evolve"),
		WorktreeBase: filepath.Dir(f.closed),
		PidAlive:     func(int) bool { return false },
		Exec: func(_ context.Context, _, _ string, _, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
			if execErr != nil {
				return 1, execErr
			}
			_, err := io.WriteString(stdout, listing)
			return 0, err
		},
	}
}

func (f processTestFixture) dispatchOptions() DispatchProcessOptions {
	return DispatchProcessOptions{
		ProjectRoot:  f.root,
		PidAlive:     func(pid int) bool { return pid == 4242 },
		CycleClosed:  func(int) bool { return false },
		RecordedTree: func(string) []proctree.Identity { return nil },
		Killable:     proctree.ProgramIn(proctree.Launchers()),
		Now:          f.now,
		TailTTL:      24 * time.Hour,
	}
}

func (f processTestFixture) dispatchTable() []proctree.Process {
	started := f.now.Add(-48 * time.Hour)
	return []proctree.Process{
		{
			Pid:     8101,
			Ppid:    1,
			Pgid:    8101,
			Started: started,
			Comm:    "node",
			Env: map[string]string{
				ipcenv.DispatchIDKey: "01R/1835/build/p999n1",
				ProjectRootEnvKey:    f.root,
			},
		},
		{
			Pid:     8102,
			Ppid:    1,
			Pgid:    8102,
			Started: started,
			Comm:    "tail",
			Args:    []string{"tail", "-f", filepath.Join(f.root, ".evolve", "runs", "x", "log.txt")},
			Env:     map[string]string{},
		},
	}
}

func (f processTestFixture) orphanListing() string {
	return fmt.Sprintf("p8001\nR1\nfcwd\nn%s\np8002\nR1\nfcwd\nn%s\np8003\nR1\nfcwd\nn%s\n",
		f.closed, filepath.Join(f.closed, "go"), f.live)
}

func TestProcessCheck_ScanCoversOrphansDispatchAndErrors(t *testing.T) {
	t.Parallel()
	f := newProcessTestFixture(t)
	table := f.dispatchTable()
	chk := processCheck{}
	if chk.Name() != "processes" {
		t.Fatalf("Name = %q, want processes", chk.Name())
	}

	src := ProcessSource{
		Reaper: proctree.Reaper{
			List: func(context.Context) ([]proctree.Process, error) { return table, nil },
		},
		Dispatch: f.dispatchOptions(),
	}
	cc := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions(f.orphanListing(), nil),
		Processes:   src,
	}
	items, err := chk.Scan(context.Background(), cc)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(items) != 4 {
		t.Fatalf("Scan items = %+v, want 4", items)
	}
	bySubject := map[string]CheckItem{}
	for _, it := range items {
		bySubject[it.Subject] = it
	}
	if it := bySubject["pid 8001"]; it.Rule != ruleFinishedCycleOrphan || !strings.Contains(it.Evidence, "cwd="+f.closed) {
		t.Errorf("orphan 8001 item = %+v", it)
	}
	if it := bySubject["pid 8101"]; it.Rule != "process.stale-dispatch" || !strings.Contains(it.Evidence, "dispatch=01R/1835/build/p999n1") {
		t.Errorf("dispatch 8101 item = %+v", it)
	}
	if it := bySubject["pid 8102"]; it.Rule != "process.log-tail" || !strings.Contains(it.Evidence, "args=") {
		t.Errorf("tail 8102 item = %+v", it)
	}

	noListCC := cc
	noListCC.Processes = ProcessSource{Dispatch: f.dispatchOptions()}
	orphanOnly, err := chk.Scan(context.Background(), noListCC)
	if err != nil || len(orphanOnly) != 2 {
		t.Fatalf("Scan without dispatch list = %+v, err = %v", orphanOnly, err)
	}

	errExec := errors.New("lsof failed")
	badOrphanCC := cc
	badOrphanCC.Worktrees = f.worktreeOptions("", errExec)
	if _, err := chk.Scan(context.Background(), badOrphanCC); err == nil {
		t.Fatal("expected Scan error when orphan listing fails")
	}

	errList := errors.New("ps failed")
	badListCC := cc
	badListCC.Processes = ProcessSource{
		Reaper: proctree.Reaper{
			List: func(context.Context) ([]proctree.Process, error) { return nil, errList },
		},
		Dispatch: f.dispatchOptions(),
	}
	if _, err := chk.Scan(context.Background(), badListCC); !errors.Is(err, errList) {
		t.Fatalf("Scan error = %v, want wrapped errList", err)
	}
}

func TestProcessCheck_ApplyReapsAndReportsErrorsAndSurvivors(t *testing.T) {
	t.Parallel()
	f := newProcessTestFixture(t)
	chk := processCheck{}

	missingSenderCC := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions(f.orphanListing(), nil),
		Processes:   ProcessSource{Dispatch: f.dispatchOptions()},
	}
	if err := chk.Apply(context.Background(), missingSenderCC); !errors.Is(err, ErrProcessSenderMissing) {
		t.Fatalf("Apply without sender = %v, want ErrProcessSenderMissing", err)
	}

	var orphansOnly []int
	orphanOnlyCC := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions(f.orphanListing(), nil),
		Processes: ProcessSource{
			Reaper: proctree.Reaper{
				Signal: func(pid int, sig syscall.Signal) error {
					if sig != syscall.SIGTERM {
						return errors.New("unexpected signal")
					}
					orphansOnly = append(orphansOnly, pid)
					return nil
				},
			},
			Dispatch: f.dispatchOptions(),
		},
	}
	if err := chk.Apply(context.Background(), orphanOnlyCC); err != nil {
		t.Fatalf("Apply orphans only: %v", err)
	}
	slices.Sort(orphansOnly)
	if !slices.Equal(orphansOnly, []int{8001, 8002}) {
		t.Fatalf("signalled orphans = %v, want [8001 8002]", orphansOnly)
	}

	table := f.dispatchTable()
	signalled := map[int][]syscall.Signal{}
	cleanCC := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions(f.orphanListing(), nil),
		Processes: ProcessSource{
			Reaper: proctree.Reaper{
				List: func(context.Context) ([]proctree.Process, error) {
					var alive []proctree.Process
					for _, p := range table {
						if len(signalled[p.Pid]) == 0 {
							alive = append(alive, p)
						}
					}
					return alive, nil
				},
				Signal: func(pid int, sig syscall.Signal) error {
					signalled[pid] = append(signalled[pid], sig)
					return nil
				},
				Sleep: func(time.Duration) {},
			},
			Dispatch: f.dispatchOptions(),
		},
	}
	if err := chk.Apply(context.Background(), cleanCC); err != nil {
		t.Fatalf("Apply clean full: %v", err)
	}
	for _, pid := range []int{8001, 8002, 8101, 8102} {
		if !slices.Equal(signalled[pid], []syscall.Signal{syscall.SIGTERM}) {
			t.Errorf("pid %d signals = %v, want [SIGTERM]", pid, signalled[pid])
		}
	}

	errSend := errors.New("eperm")
	var continued []int
	signalFailCC := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions(f.orphanListing(), nil),
		Processes: ProcessSource{
			Reaper: proctree.Reaper{
				Signal: func(pid int, _ syscall.Signal) error {
					if pid == 8001 {
						return errSend
					}
					continued = append(continued, pid)
					return nil
				},
			},
			Dispatch: f.dispatchOptions(),
		},
	}
	if err := chk.Apply(context.Background(), signalFailCC); !errors.Is(err, errSend) {
		t.Fatalf("Apply signal failure = %v, want wrapped errSend", err)
	}
	if !slices.Equal(continued, []int{8002}) {
		t.Errorf("continued signalling = %v, want [8002]", continued)
	}

	listErrCC := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions("", errors.New("lsof broke")),
		Processes: ProcessSource{
			Reaper: proctree.Reaper{
				List:   func(context.Context) ([]proctree.Process, error) { return nil, errors.New("ps broke") },
				Signal: func(int, syscall.Signal) error { return nil },
				Sleep:  func(time.Duration) {},
			},
			Dispatch: f.dispatchOptions(),
		},
	}
	if err := chk.Apply(context.Background(), listErrCC); err == nil {
		t.Fatal("expected Apply error on orphan and dispatch listing failures")
	}

	survivorSignals := map[int][]syscall.Signal{}
	survivorCC := CheckContext{
		ProjectRoot: f.root,
		EvolveDir:   filepath.Join(f.root, ".evolve"),
		Worktrees:   f.worktreeOptions("", nil),
		Processes: ProcessSource{
			Reaper: proctree.Reaper{
				List: func(context.Context) ([]proctree.Process, error) { return table[:1], nil },
				Signal: func(pid int, sig syscall.Signal) error {
					survivorSignals[pid] = append(survivorSignals[pid], sig)
					return nil
				},
				Sleep: func(time.Duration) {},
			},
			Dispatch: f.dispatchOptions(),
		},
	}
	if err := chk.Apply(context.Background(), survivorCC); err == nil {
		t.Fatal("expected Apply error when a process survives SIGKILL")
	}
	if !slices.Equal(survivorSignals[8101], []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}) {
		t.Errorf("survivor signals = %v, want [SIGTERM SIGKILL]", survivorSignals[8101])
	}
	var _ sysexec.RunFunc = cleanCC.Worktrees.Exec
}
