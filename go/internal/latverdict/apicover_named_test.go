package latverdict

import "testing"

func TestExportedSymbols_AreNamedAndWorkThroughTheEntryPoint(t *testing.T) {
	t.Parallel()
	var (
		v      Verdict = Different
		res    Result  = Judge(seq(1, 10), seq(101, 110), DefaultNoiseFloor)
		mw             = MannWhitneyP(seq(1, 10), seq(101, 110))
		ks             = KolmogorovSmirnovP(seq(1, 10), seq(101, 110))
		median         = Median(seq(1, 3))
	)
	if res.Verdict != v || mw >= DifferentP || ks >= DifferentP || median != 2 || Same == Unknown || NTooSmall == Same {
		t.Errorf("result = %+v mw %v ks %v median %v", res, mw, ks, median)
	}
}
