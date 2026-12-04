package latverdict

import (
	"math"
	"testing"
)

func seq(from, to float64) []float64 {
	var out []float64
	for v := from; v <= to; v++ {
		out = append(out, v)
	}
	return out
}

func repeat(v float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func steps(from, step float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = from + step*float64(i)
	}
	return out
}

func within(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

func TestMannWhitneyP_MatchesTheRNormalApproximationOfTenAgainstTenSeparated(t *testing.T) {
	t.Parallel()
	got := MannWhitneyP(seq(1, 10), seq(11, 20))
	if !within(got, 0.0001827, 2e-7) {
		t.Errorf("p = %.7f, want 0.0001827 (R wilcox.test(1:10, 11:20, exact=FALSE), continuity on)", got)
	}
}

func TestMannWhitneyP_TieCorrectionMatchesTheHandWorkedTwoByTwo(t *testing.T) {
	t.Parallel()
	got := MannWhitneyP([]float64{1, 2}, []float64{2, 3})
	if !within(got, 0.4142, 5e-4) {
		t.Errorf("p = %.4f, want 0.4142 (U1 0.5, mu 2, sigma^2 = 4/12*(5-6/12) = 1.5, z = (1.5-0.5)/sqrt(1.5))", got)
	}
}

func TestMannWhitneyP_AllValuesTiedIsOne(t *testing.T) {
	t.Parallel()
	if got := MannWhitneyP(repeat(5, 4), repeat(5, 6)); got != 1 {
		t.Errorf("p = %v, want 1 when no value differs", got)
	}
}

func TestMannWhitneyP_AnEmptySampleIsOne(t *testing.T) {
	t.Parallel()
	if got := MannWhitneyP(nil, seq(1, 5)); got != 1 {
		t.Errorf("p = %v, want 1", got)
	}
	if got := MannWhitneyP(seq(1, 5), nil); got != 1 {
		t.Errorf("p = %v, want 1", got)
	}
}

func TestMannWhitneyP_IsSymmetricInItsSamples(t *testing.T) {
	t.Parallel()
	a, b := seq(1, 10), seq(5, 14)
	if x, y := MannWhitneyP(a, b), MannWhitneyP(b, a); !within(x, y, 1e-12) {
		t.Errorf("p(a,b) = %v, p(b,a) = %v", x, y)
	}
}

func TestMannWhitneyP_ACloseCallNeverGoesBelowHalfAContinuityStep(t *testing.T) {
	t.Parallel()
	if got := MannWhitneyP([]float64{1}, []float64{2}); got != 1 {
		t.Errorf("p = %v, want 1 when |U-mu| is not over the continuity step", got)
	}
}

func TestKsStatistic_IsTheLargestGapOfTheTwoCumulativeShares(t *testing.T) {
	t.Parallel()
	if got := ksStatistic([]float64{1, 2, 3, 4}, []float64{3, 4, 5, 6}); !within(got, 0.5, 1e-12) {
		t.Errorf("D = %v, want 0.5", got)
	}
	if got := ksStatistic(seq(1, 10), seq(11, 20)); !within(got, 1, 1e-12) {
		t.Errorf("D = %v, want 1 for separated samples", got)
	}
	if got := ksStatistic(seq(1, 5), seq(1, 5)); got != 0 {
		t.Errorf("D = %v, want 0 for equal samples", got)
	}
}

func TestKsStatistic_TiesAcrossSamplesStepTogether(t *testing.T) {
	t.Parallel()
	if got := ksStatistic([]float64{1, 1, 2}, []float64{1, 2, 2}); !within(got, 1.0/3, 1e-12) {
		t.Errorf("D = %v, want 1/3", got)
	}
}

func TestKolmogorovQ_MatchesTheCriticalValuesOfTheKolmogorovDistribution(t *testing.T) {
	t.Parallel()
	cases := []struct{ lambda, want, tol float64 }{
		{1.358, 0.05, 5e-4},
		{1.628, 0.01, 1e-4},
		{1.0, 0.27, 1e-3},
		{0.1, 1, 0},
	}
	for _, c := range cases {
		if got := kolmogorovQ(c.lambda); !within(got, c.want, c.tol) {
			t.Errorf("Q(%v) = %v, want %v (Massey 1951 critical values 1.358 and 1.628)", c.lambda, got, c.want)
		}
	}
}

func TestKolmogorovSmirnovP_SeparatedTenAgainstTenIsTiny(t *testing.T) {
	t.Parallel()
	if got := KolmogorovSmirnovP(seq(1, 10), seq(11, 20)); got > 1e-4 || got <= 0 {
		t.Errorf("p = %v, want a small positive value", got)
	}
	if got := KolmogorovSmirnovP(seq(1, 10), seq(1, 10)); got != 1 {
		t.Errorf("p = %v, want 1 for equal samples", got)
	}
	if got := KolmogorovSmirnovP(nil, seq(1, 10)); got != 1 {
		t.Errorf("p = %v, want 1 for an empty sample", got)
	}
}

func TestMedian_TakesTheMiddleOrTheMeanOfTheTwoMiddles(t *testing.T) {
	t.Parallel()
	if got := Median([]float64{9, 1, 5}); got != 5 {
		t.Errorf("median = %v, want 5", got)
	}
	if got := Median([]float64{4, 1, 3, 2}); got != 2.5 {
		t.Errorf("median = %v, want 2.5", got)
	}
	if got := Median(nil); got != 0 {
		t.Errorf("median of nothing = %v, want 0", got)
	}
	in := []float64{3, 1, 2}
	Median(in)
	if in[0] != 3 || in[1] != 1 || in[2] != 2 {
		t.Errorf("Median reordered its input: %v", in)
	}
}

func TestVerdict_TheReportOnlyVerdictsHaveTheirWordsAndNeverComeFromJudge(t *testing.T) {
	t.Parallel()
	if NotMeasured != "not measured" || NoReference != "no reference" {
		t.Errorf("words = %q and %q", NotMeasured, NoReference)
	}
	for _, got := range []Verdict{Judge(nil, nil, DefaultNoiseFloor).Verdict, Judge(seq(1, 10), seq(1, 10), DefaultNoiseFloor).Verdict} {
		if got == NotMeasured || got == NoReference {
			t.Errorf("Judge gave the report-only verdict %q", got)
		}
	}
}

func TestResult_DeltaPctIsTheRelativeDeltaInPercent(t *testing.T) {
	t.Parallel()
	got := Judge(seq(100, 119), seq(50, 69), DefaultNoiseFloor)
	if want := got.Delta * 100; got.DeltaPct() != want || got.DeltaPct() > -45.6 || got.DeltaPct() < -45.7 {
		t.Errorf("DeltaPct = %v for delta %v, want %v (about -45.66)", got.DeltaPct(), got.Delta, want)
	}
}

func TestVerdict_DifferentNeedsThePValueAndTheNoiseFloor(t *testing.T) {
	t.Parallel()
	tight := steps(100, 0.1, 10)
	cases := []struct {
		name       string
		ref, after []float64
		floor      float64
		want       Verdict
		wantSign   float64
	}{
		{"separated and far above the floor", steps(100, 1, 10), steps(200, 1, 10), 0.10, Different, 1},
		{"separated and far below the floor of change", steps(100, 1, 10), steps(20, 1, 10), 0.10, Different, -1},
		{"separated but inside the noise floor", tight, steps(105, 0.1, 10), 0.10, Same, 1},
		{"a delta of exactly the floor is not above it", repeat(100, 10), repeat(110, 10), 0.10, Same, 1},
		{"a delta one point over the floor", repeat(100, 10), repeat(111, 10), 0.10, Different, 1},
		{"p between 0.01 and 0.05 is unknown whatever the delta", seq(1, 10), seq(5, 14), 0.10, Unknown, 1},
		{"identical samples", seq(1, 10), seq(1, 10), 0.10, Same, 0},
		{"Mann-Whitney alone reaches 0.01", seq(1, 100), seq(16, 115), 0.10, Different, 1},
		{"Kolmogorov-Smirnov alone reaches 0.01", steps(50, 0.01, 20), append(seq(10, 17), seq(81, 92)...), 0.10, Different, 1},
	}
	for _, c := range cases {
		got := Judge(c.ref, c.after, c.floor)
		if got.Verdict != c.want {
			t.Errorf("%s: verdict = %s (pMW %.5f, pKS %.5f, delta %.3f), want %s", c.name, got.Verdict, got.PMW, got.PKS, got.Delta, c.want)
		}
		if c.wantSign > 0 && got.Delta <= 0 || c.wantSign < 0 && got.Delta >= 0 || c.wantSign == 0 && got.Delta != 0 {
			t.Errorf("%s: delta = %v, want sign %v", c.name, got.Delta, c.wantSign)
		}
	}
}

func TestVerdict_TheVerdictCarriesBothPValuesAndTheSampleCounts(t *testing.T) {
	t.Parallel()
	got := Judge(seq(1, 10), seq(11, 20), DefaultNoiseFloor)
	if !within(got.PMW, 0.0001827, 2e-7) || got.PKS <= 0 || got.PKS > 1e-4 || got.RefN != 10 || got.AfterN != 10 {
		t.Errorf("result = %+v", got)
	}
}

func TestVerdict_TheMinimumNIsEightOnEachSide(t *testing.T) {
	t.Parallel()
	if got := Judge(seq(1, 7), seq(101, 120), 0.10); got.Verdict != NTooSmall {
		t.Errorf("7 reference samples: verdict = %s, want n too small", got.Verdict)
	}
	if got := Judge(seq(101, 120), seq(1, 7), 0.10); got.Verdict != NTooSmall {
		t.Errorf("7 after samples: verdict = %s, want n too small", got.Verdict)
	}
	if got := Judge(seq(1, 8), seq(101, 108), 0.10); got.Verdict != Different {
		t.Errorf("8 and 8 samples: verdict = %s, want DIFFERENT", got.Verdict)
	}
	if got := Judge(nil, nil, 0.10); got.Verdict != NTooSmall || got.Delta != 0 {
		t.Errorf("empty samples: %+v, want n too small", got)
	}
}

func TestVerdict_AZeroReferenceMedianHasNoRelativeDelta(t *testing.T) {
	t.Parallel()
	got := Judge(repeat(0, 10), repeat(5, 10), 0.10)
	if got.Delta != 0 || got.Verdict != Same {
		t.Errorf("result = %+v, want delta 0 and SAME", got)
	}
}

func TestVerdict_TheDefaultsAreTheSpecValues(t *testing.T) {
	t.Parallel()
	if DifferentP != 0.01 || UnknownP != 0.05 || DefaultNoiseFloor != 0.10 || MinSamples != 8 {
		t.Errorf("defaults = %v %v %v %v", DifferentP, UnknownP, DefaultNoiseFloor, MinSamples)
	}
}
