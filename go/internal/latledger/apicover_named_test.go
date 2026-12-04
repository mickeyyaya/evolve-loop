package latledger

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

func TestExportedSymbols_AreNamedAndWorkThroughTheEntryPoint(t *testing.T) {
	t.Parallel()
	var (
		side   Side = Side{Waves: []int{1}, N: 1}
		test   Test = Test{NoiseFloor: latverdict.DefaultNoiseFloor}
		spec   Spec = specOf("wave")
		row    Row  = NewRow(spec, seq(100, 119), seq(50, 69))
		store  Store
		status latverdict.Verdict = StatusOf([]Row{row}, "t2a")
	)
	_ = store
	if side.N != 1 || test.NoiseFloor == 0 || !row.Gain() || row.Loss() || status != latverdict.Different || !Gained([]Row{row}, "t2a") || MethodShadow != Methods[3] {
		t.Errorf("row = %+v status %q", row, status)
	}
	if _, ok := Latest([]Row{row}, "t2a"); !ok {
		t.Error("Latest lost the row")
	}
}
