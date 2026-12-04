// Package latverdict gives the Track M verdict of layered latency: two samples of one segment, the reference and the waves after a change, compared by Mann-Whitney U and Kolmogorov-Smirnov. See docs/architecture/packages/internal-latverdict.md.
package latverdict

import (
	"math"
	"slices"
	"sort"
)

type Verdict string

const (
	Different Verdict = "DIFFERENT"
	Same      Verdict = "SAME"
	Unknown   Verdict = "UNKNOWN"
	NTooSmall Verdict = "n too small"

	NotMeasured Verdict = "not measured"
	NoReference Verdict = "no reference"
)

const (
	DifferentP        = 0.01
	UnknownP          = 0.05
	DefaultNoiseFloor = 0.10
	MinSamples        = 8

	percent = 100

	continuityStep   = 0.5
	ksSmallLambda    = 0.2
	ksSeriesTerms    = 100
	ksFinitePad      = 0.12
	ksFiniteScale    = 0.11
	normalTwoSidedBy = math.Sqrt2
)

type Result struct {
	Verdict Verdict `json:"verdict"`
	PMW     float64 `json:"p_mann_whitney"`
	PKS     float64 `json:"p_kolmogorov_smirnov"`
	Delta   float64 `json:"delta"`
	RefN    int     `json:"ref_n"`
	AfterN  int     `json:"after_n"`
}

func (r Result) DeltaPct() float64 { return r.Delta * percent }

func Judge(ref, after []float64, noiseFloor float64) Result {
	res := Result{
		PMW: MannWhitneyP(ref, after), PKS: KolmogorovSmirnovP(ref, after),
		Delta: relativeDelta(Median(ref), Median(after)), RefN: len(ref), AfterN: len(after),
	}
	p := math.Min(res.PMW, res.PKS)
	switch {
	case len(ref) < MinSamples || len(after) < MinSamples:
		res.Verdict = NTooSmall
	case p <= DifferentP && math.Abs(res.Delta) > noiseFloor:
		res.Verdict = Different
	case p > DifferentP && p <= UnknownP:
		res.Verdict = Unknown
	default:
		res.Verdict = Same
	}
	return res
}

func relativeDelta(ref, after float64) float64 {
	if ref <= 0 {
		return 0
	}
	return (after - ref) / ref
}

func Median(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	sorted := slices.Clone(x)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func MannWhitneyP(a, b []float64) float64 {
	n1, n2 := float64(len(a)), float64(len(b))
	if n1 == 0 || n2 == 0 {
		return 1
	}
	rankSumA, tieTerm := rankSums(a, b)
	n := n1 + n2
	u := rankSumA - n1*(n1+1)/2
	variance := n1 * n2 / 12 * ((n + 1) - tieTerm/(n*(n-1)))
	if variance <= 0 {
		return 1
	}
	z := math.Max(math.Abs(u-n1*n2/2)-continuityStep, 0) / math.Sqrt(variance)
	return math.Min(math.Erfc(z/normalTwoSidedBy), 1)
}

type ranked struct {
	value float64
	inA   bool
}

func rankSums(a, b []float64) (float64, float64) {
	all := make([]ranked, 0, len(a)+len(b))
	for _, v := range a {
		all = append(all, ranked{v, true})
	}
	for _, v := range b {
		all = append(all, ranked{v, false})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].value < all[j].value })
	var rankSumA, tieTerm float64
	for i := 0; i < len(all); {
		j := i
		for j < len(all) && all[j].value == all[i].value {
			j++
		}
		mid := float64(i+j+1) / 2
		for _, r := range all[i:j] {
			if r.inA {
				rankSumA += mid
			}
		}
		t := float64(j - i)
		tieTerm += t*t*t - t
		i = j
	}
	return rankSumA, tieTerm
}

func KolmogorovSmirnovP(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 1
	}
	n1, n2 := float64(len(a)), float64(len(b))
	ne := math.Sqrt(n1 * n2 / (n1 + n2))
	return kolmogorovQ((ne + ksFinitePad + ksFiniteScale/ne) * ksStatistic(a, b))
}

func ksStatistic(a, b []float64) float64 {
	sa, sb := slices.Clone(a), slices.Clone(b)
	sort.Float64s(sa)
	sort.Float64s(sb)
	var d float64
	for i, j := 0, 0; i < len(sa) || j < len(sb); {
		next := nextValue(sa, sb, i, j)
		for i < len(sa) && sa[i] == next {
			i++
		}
		for j < len(sb) && sb[j] == next {
			j++
		}
		d = math.Max(d, math.Abs(float64(i)/float64(len(sa))-float64(j)/float64(len(sb))))
	}
	return d
}

func nextValue(sa, sb []float64, i, j int) float64 {
	switch {
	case i >= len(sa):
		return sb[j]
	case j >= len(sb):
		return sa[i]
	}
	return math.Min(sa[i], sb[j])
}

func kolmogorovQ(lambda float64) float64 {
	if lambda < ksSmallLambda {
		return 1
	}
	var sum float64
	sign := 1.0
	for j := 1; j <= ksSeriesTerms; j++ {
		sum += sign * math.Exp(-2*float64(j*j)*lambda*lambda)
		sign = -sign
	}
	return math.Min(math.Max(2*sum, 0), 1)
}
