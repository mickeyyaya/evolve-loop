package lanetime

import (
	"math"
	"slices"
	"time"
)

const (
	noiseRuleSigmas  = 4.0
	noiseArmFloor    = 4
	noiseSmallChange = 1.2
	noiseLargeChange = 2.0
	noiseCallSuffix  = " call duration"
	noiseShippedLane = "lane time, shipped cycles"
	noiseStartedLane = "lane time, all started cycles"
	noiseShipPhase   = "ship"
	noiseShipVerdict = "PASS"
	noiseSplitInTwo  = 2.0
)

type NoiseRow struct {
	Metric   string        `json:"metric"`
	N        int           `json:"n"`
	TooSmall bool          `json:"too_small,omitempty"`
	GeoMean  time.Duration `json:"geo_mean,omitempty"`
	SLog     float64       `json:"s_log,omitempty"`
	MDE      float64       `json:"mde_ratio,omitempty"`
	PerArm20 int           `json:"per_arm_20pct,omitempty"`
	PerArm2x int           `json:"per_arm_2x,omitempty"`
}

func NoiseOf(waves [][]CycleSample) []NoiseRow {
	series := map[string][][]float64{noiseShippedLane: nil, noiseStartedLane: nil}
	for _, cycles := range waves {
		for metric, durations := range noiseMetricsOf(cycles) {
			series[metric] = append(series[metric], logSeconds(durations))
		}
	}
	var calls []string
	for metric := range series {
		if metric != noiseShippedLane && metric != noiseStartedLane {
			calls = append(calls, metric)
		}
	}
	slices.Sort(calls)
	rows := make([]NoiseRow, 0, len(series))
	for _, metric := range append(calls, noiseShippedLane, noiseStartedLane) {
		rows = append(rows, noiseRowOf(metric, series[metric]))
	}
	return rows
}

func noiseMetricsOf(cycles []CycleSample) map[string][]time.Duration {
	metrics := map[string][]time.Duration{noiseShippedLane: nil, noiseStartedLane: nil}
	for _, c := range cycles {
		metrics[noiseStartedLane] = append(metrics[noiseStartedLane], c.Lane)
		if shippedCycle(c) {
			metrics[noiseShippedLane] = append(metrics[noiseShippedLane], c.Lane)
		}
		for _, p := range c.Phases {
			metrics[p.Phase+noiseCallSuffix] = append(metrics[p.Phase+noiseCallSuffix], p.Model)
		}
	}
	return metrics
}

func shippedCycle(c CycleSample) bool {
	return slices.ContainsFunc(c.Phases, func(p PhaseSample) bool {
		return p.Phase == noiseShipPhase && p.Verdict == noiseShipVerdict
	})
}

func logSeconds(durations []time.Duration) []float64 {
	logs := make([]float64, 0, len(durations))
	for _, d := range durations {
		if d > 0 {
			logs = append(logs, math.Log(d.Seconds()))
		}
	}
	return logs
}

func noiseRowOf(metric string, perWave [][]float64) NoiseRow {
	var n, df int
	var sum float64
	for _, logs := range perWave {
		n += len(logs)
		df += max(len(logs)-1, 0)
		sum += total(logs)
	}
	row := NoiseRow{Metric: metric, N: n}
	if n < noiseArmFloor || df == 0 {
		row.TooSmall = true
		return row
	}
	var squares float64
	for _, logs := range perWave {
		squares += squaresAboutMean(logs)
	}
	row.GeoMean = time.Duration(math.Exp(sum/float64(n)) * float64(time.Second))
	row.SLog = math.Sqrt(squares / float64(df))
	row.MDE = mdeRatio(row.SLog, n)
	row.PerArm20 = nPerArm(row.SLog, noiseSmallChange)
	row.PerArm2x = nPerArm(row.SLog, noiseLargeChange)
	return row
}

func total(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum
}

func squaresAboutMean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	mean := total(values) / float64(len(values))
	var squares float64
	for _, v := range values {
		squares += (v - mean) * (v - mean)
	}
	return squares
}

func mdeRatio(sLog float64, n int) float64 {
	return math.Exp(noiseRuleSigmas * sLog / math.Sqrt(float64(n)/noiseSplitInTwo))
}

func nPerArm(sLog, ratio float64) int {
	shift := math.Log(ratio)
	need := math.Ceil(noiseRuleSigmas * noiseRuleSigmas * sLog * sLog / (shift * shift))
	return max(int(need), noiseArmFloor)
}
