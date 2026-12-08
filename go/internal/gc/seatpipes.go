package gc

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

const seatPipeProgram = "cat"

type SeatPipePlan struct {
	Stop   []proctree.Process
	Spared []proctree.Process
}

type SeatPipeReport struct {
	Stopped []proctree.Process
	Spared  []proctree.Process
	Errors  []string
}

func seatPipeReader(o DispatchProcessOptions, p proctree.Process) (reader, finished bool) {
	if p.Ppid != 1 || filepath.Base(p.Comm) != seatPipeProgram {
		return false, false
	}
	_, id, ok := o.tag(p)
	if !ok {
		return false, false
	}
	return true, !o.PidAlive(id.Owner)
}

func PlanSeatPipeReaders(table []proctree.Process, o DispatchProcessOptions) SeatPipePlan {
	var plan SeatPipePlan
	for _, p := range table {
		reader, finished := seatPipeReader(o, p)
		switch {
		case !reader:
		case finished:
			plan.Stop = append(plan.Stop, p)
		default:
			plan.Spared = append(plan.Spared, p)
		}
	}
	return plan
}

func seatPipeFinished(o DispatchProcessOptions) proctree.Proof {
	return func(p proctree.Process) bool {
		reader, finished := seatPipeReader(o, p)
		return reader && finished
	}
}

func ReapSeatPipeReaders(ctx context.Context, r proctree.Reaper, o DispatchProcessOptions) SeatPipeReport {
	var rep SeatPipeReport
	table, err := r.List(ctx)
	if err != nil {
		rep.Errors = append(rep.Errors, "list processes: "+err.Error())
		return rep
	}
	plan := PlanSeatPipeReaders(table, o)
	rep.Spared = plan.Spared
	if len(plan.Stop) == 0 {
		return rep
	}
	done := r.Reap(ctx, seatPipeFinished(o))
	rep.Stopped = done.Terminated
	rep.Errors = append(rep.Errors, done.Errors...)
	for _, p := range done.Survivors {
		rep.Errors = append(rep.Errors, fmt.Sprintf("pid %d (%s) is alive after SIGKILL", p.Pid, p.Comm))
	}
	return rep
}
