package gc

import (
	"context"
	"errors"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

const (
	seatPipeRoot      = "/work/project"
	seatPipeOtherRoot = "/work/other-project"
	seatFinishedLease = "01R/1700/build/p999n1"
	seatLiveLease     = "01R/1800/build/p4242n1"
	seatLiveOwner     = 4242
)

func seatReader(pid, ppid int, comm, lease, root string) proctree.Process {
	env := map[string]string{}
	if lease != "" {
		env[ipcenv.DispatchIDKey] = lease
	}
	if root != "" {
		env[ProjectRootEnvKey] = root
	}
	return proctree.Process{Pid: pid, Ppid: ppid, Comm: comm, Args: []string{comm}, Started: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Env: env}
}

func seatTable() []proctree.Process {
	return []proctree.Process{
		seatReader(9101, 1, "cat", seatFinishedLease, seatPipeRoot),
		seatReader(9102, 1, "cat", seatLiveLease, seatPipeRoot),
		seatReader(9103, 1, "cat", "", ""),
		seatReader(9104, 1, "concat", seatFinishedLease, seatPipeRoot),
		seatReader(9105, 1, "/usr/bin/cat", seatFinishedLease, seatPipeRoot),
		seatReader(9106, 4321, "cat", seatFinishedLease, seatPipeRoot),
		seatReader(9107, 1, "cat", seatFinishedLease, seatPipeOtherRoot),
		seatReader(9108, 1, "node", seatFinishedLease, seatPipeRoot),
		seatReader(9109, 1, "cat", seatFinishedLease, ""),
		seatReader(9110, 1, "cat", "not-a-dispatch-id", seatPipeRoot),
	}
}

func seatOptions() DispatchProcessOptions {
	return DispatchProcessOptions{
		ProjectRoot: seatPipeRoot,
		PidAlive:    func(pid int) bool { return pid == seatLiveOwner },
		Now:         time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
	}
}

func pidsOf(procs []proctree.Process) []int {
	var out []int
	for _, p := range procs {
		out = append(out, p.Pid)
	}
	slices.Sort(out)
	return out
}

type seatHost struct {
	table []proctree.Process
	sent  []int
	fail  map[int]error
}

func (h *seatHost) list(context.Context) ([]proctree.Process, error) {
	var out []proctree.Process
	for _, p := range h.table {
		if !slices.Contains(h.sent, p.Pid) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (h *seatHost) signal(pid int, _ syscall.Signal) error {
	if err := h.fail[pid]; err != nil {
		return err
	}
	h.sent = append(h.sent, pid)
	return nil
}

func (h *seatHost) reaper() proctree.Reaper {
	return proctree.Reaper{List: h.list, Signal: h.signal, Sleep: func(time.Duration) {}}
}

func TestPlanSeatPipeReaders_StopsOnlyACatOfAFinishedLeaseWhoseParentIsInit(t *testing.T) {
	t.Parallel()
	plan := PlanSeatPipeReaders(seatTable(), seatOptions())
	if got, want := pidsOf(plan.Stop), []int{9101, 9105}; !slices.Equal(got, want) {
		t.Errorf("Stop = %v, want %v", got, want)
	}
}

func TestPlanSeatPipeReaders_SparesTheReaderOfALiveSeatAndReportsItApart(t *testing.T) {
	t.Parallel()
	plan := PlanSeatPipeReaders(seatTable(), seatOptions())
	if got, want := pidsOf(plan.Spared), []int{9102}; !slices.Equal(got, want) {
		t.Errorf("Spared = %v, want %v", got, want)
	}
	if slices.Contains(pidsOf(plan.Stop), 9102) {
		t.Errorf("Stop holds pid 9102, the reader of a live lease")
	}
}

func TestPlanSeatPipeReaders_AnUnrelatedCatIsNeitherStoppedNorSpared(t *testing.T) {
	t.Parallel()
	plan := PlanSeatPipeReaders(seatTable(), seatOptions())
	seen := append(pidsOf(plan.Stop), pidsOf(plan.Spared)...)
	for _, pid := range []int{9103, 9106, 9107, 9109, 9110} {
		if slices.Contains(seen, pid) {
			t.Errorf("pid %d is a cat with no valid lease of this project or a parent other than init, yet the plan holds it", pid)
		}
	}
}

func TestPlanSeatPipeReaders_ANameCloseToCatOrAnotherProgramOfAFinishedLeaseIsNeverSelected(t *testing.T) {
	t.Parallel()
	plan := PlanSeatPipeReaders(seatTable(), seatOptions())
	seen := append(pidsOf(plan.Stop), pidsOf(plan.Spared)...)
	for _, pid := range []int{9104, 9108} {
		if slices.Contains(seen, pid) {
			t.Errorf("pid %d has a finished lease but is not the cat program, yet the plan holds it", pid)
		}
	}
}

func TestPlanSeatPipeReaders_AnEmptyTableHoldsNothing(t *testing.T) {
	t.Parallel()
	plan := PlanSeatPipeReaders(nil, seatOptions())
	if len(plan.Stop) != 0 || len(plan.Spared) != 0 {
		t.Errorf("plan over an empty table = %+v, want empty", plan)
	}
}

func TestReapSeatPipeReaders_SignalsByPidOnlyTheFinishedLeaseOrphansAndCountsThem(t *testing.T) {
	t.Parallel()
	h := &seatHost{table: seatTable()}
	rep := ReapSeatPipeReaders(context.Background(), h.reaper(), seatOptions())
	slices.Sort(h.sent)
	if want := []int{9101, 9105}; !slices.Equal(h.sent, want) {
		t.Errorf("signals went to %v, want %v", h.sent, want)
	}
	if got, want := pidsOf(rep.Stopped), []int{9101, 9105}; !slices.Equal(got, want) {
		t.Errorf("Stopped = %v, want %v", got, want)
	}
	if got, want := pidsOf(rep.Spared), []int{9102}; !slices.Equal(got, want) {
		t.Errorf("Spared = %v, want %v", got, want)
	}
	if len(rep.Errors) != 0 {
		t.Errorf("Errors = %v, want none", rep.Errors)
	}
}

func TestReapSeatPipeReaders_ALiveSeatReaderIsNeverSignalled(t *testing.T) {
	t.Parallel()
	h := &seatHost{table: []proctree.Process{seatReader(9102, 1, "cat", seatLiveLease, seatPipeRoot), seatReader(9103, 1, "cat", "", "")}}
	rep := ReapSeatPipeReaders(context.Background(), h.reaper(), seatOptions())
	if len(h.sent) != 0 || len(rep.Stopped) != 0 {
		t.Errorf("signals=%v stopped=%v, want none for a live seat and an unrelated cat", h.sent, rep.Stopped)
	}
	if got := pidsOf(rep.Spared); !slices.Equal(got, []int{9102}) {
		t.Errorf("Spared = %v, want [9102]", got)
	}
}

func TestReapSeatPipeReaders_AFailedSignalIsAnErrorAndTheOtherReaderIsStillStopped(t *testing.T) {
	t.Parallel()
	h := &seatHost{table: seatTable(), fail: map[int]error{9101: errors.New("operation not permitted")}}
	rep := ReapSeatPipeReaders(context.Background(), h.reaper(), seatOptions())
	if len(rep.Errors) == 0 {
		t.Errorf("Errors is empty, want the failed signal to pid 9101")
	}
	if got := pidsOf(rep.Stopped); !slices.Equal(got, []int{9105}) {
		t.Errorf("Stopped = %v, want [9105] only", got)
	}
}

func TestReapSeatPipeReaders_AListFailureIsAnErrorAndSignalsNothing(t *testing.T) {
	t.Parallel()
	h := &seatHost{table: seatTable()}
	r := h.reaper()
	r.List = func(context.Context) ([]proctree.Process, error) { return nil, errors.New("ps failed") }
	rep := ReapSeatPipeReaders(context.Background(), r, seatOptions())
	if len(rep.Errors) == 0 || len(h.sent) != 0 || len(rep.Stopped) != 0 {
		t.Errorf("report=%+v signals=%v, want an error and no signal", rep, h.sent)
	}
}
