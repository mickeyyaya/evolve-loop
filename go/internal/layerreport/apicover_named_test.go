package layerreport

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

func TestExportedSymbols_AreNamedAndWorkThroughTheEntryPoint(t *testing.T) {
	t.Parallel()
	var (
		seg  Segment   = Segment{Layer: "L2", Name: "build"}
		tree Tree      = TreeOf(todaysCycle(7))
		col  Collected = Collect(nil)
		rep  Report    = Build(col, col, latverdict.DefaultNoiseFloor)
		_    Row       = rep.Lane
		_    ResidualRow
		_    Residual
	)
	path, err := PathOf(todaysCycle(7))
	var _ OnPath = path[0]
	if err != nil || seg.Name != "build" || tree.Root != "cycle-7" || Allowance <= 0 || len(col.Series("L2", "build")) != 0 {
		t.Errorf("err %v seg %+v tree %q", err, seg, tree.Root)
	}
}
