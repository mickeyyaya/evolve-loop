package gc

import (
	"context"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

func TestSeatPipeTypes_ReportAndPlanStartEmpty(t *testing.T) {
	t.Parallel()
	var plan SeatPipePlan
	var rep SeatPipeReport
	if len(plan.Stop)+len(plan.Spared)+len(rep.Stopped)+len(rep.Spared)+len(rep.Errors) != 0 {
		t.Errorf("zero values are not empty: %+v %+v", plan, rep)
	}
}

func TestReapSeatPipeReaders_AReaderThatSurvivesSIGKILLIsAnError(t *testing.T) {
	t.Parallel()
	h := &seatHost{table: []proctree.Process{seatReader(9101, 1, "cat", seatFinishedLease, seatPipeRoot)}}
	r := h.reaper()
	r.List = func(context.Context) ([]proctree.Process, error) { return h.table, nil }
	rep := ReapSeatPipeReaders(context.Background(), r, seatOptions())
	if len(rep.Errors) == 0 {
		t.Errorf("Errors is empty, want the survivor of SIGKILL")
	}
}
