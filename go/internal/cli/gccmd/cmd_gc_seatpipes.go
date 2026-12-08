package gccmd

import (
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

func (r gcRun) seatPipeReaders(projectRoot string) bool {
	host := Processes()
	o := r.dispatchOptions(host, projectRoot, 0)
	if r.dryRun {
		table, err := host.List(r.ctx)
		if err != nil {
			fmt.Fprintf(r.stderr, "evolve gc: seat pipe reader sweep skipped: %v\n", err)
			return true
		}
		plan := gc.PlanSeatPipeReaders(table, o)
		r.summary("%d seat pipe reader(s) would be stopped", "", len(plan.Stop))
		for _, p := range plan.Stop {
			fmt.Fprintf(r.stdout, "  WOULD-STOP pid=%d comm=%q dispatch=%q\n", p.Pid, p.Comm, p.Env[ipcenv.DispatchIDKey])
		}
		if len(plan.Spared) > 0 {
			fmt.Fprintf(r.stdout, "evolve gc --dry-run: %d seat pipe reader(s) spared (live seat)\n", len(plan.Spared))
		}
		return false
	}
	rep := gc.ReapSeatPipeReaders(r.ctx, host.reaper(), o)
	fmt.Fprintf(r.stdout, "evolve gc: stopped %d seat pipe reader(s)\n", len(rep.Stopped))
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: seat pipe reader error: %s\n", e)
	}
	return len(rep.Errors) > 0
}
