package lanetime

import "strconv"

const (
	CodeComposedVerify = "HOST_COMPOSED_VERIFY"
	CodeTestRusage     = "HOST_TEST_RUSAGE"
	CodeScanTally      = "SHIP_SCAN_SHADOW_TALLY"

	sourceFloor     = "build-floor"
	sourceScan      = "ship-scan"
	usageMeasured   = "measured"
	verifyGreen     = "green"
	verifyRed       = "red"
	millisPerSecond = 1000
)

type SiteTime struct {
	N     int      `json:"n"`
	TP50S *float64 `json:"t_p50_s"`
	TP90S *float64 `json:"t_p90_s"`
}

type ComposedVerify struct {
	NT     int                 `json:"n_t"`
	NPInt  int                 `json:"n_pint"`
	PInt   *float64            `json:"p_int"`
	TP50S  *float64            `json:"t_p50_s"`
	TP90S  *float64            `json:"t_p90_s"`
	BySite map[string]SiteTime `json:"t_by_site"`
}

type StepCPU struct {
	N     int     `json:"n"`
	CPUS  float64 `json:"cpu_s"`
	WallS float64 `json:"wall_s"`
}

type CPUMeasure struct {
	N            int                `json:"n"`
	Unavailable  int                `json:"unavailable"`
	CPUTotalS    *float64           `json:"cpu_total_s"`
	PeakRSSMaxMB *float64           `json:"peak_rss_max_mb"`
	ByStep       map[string]StepCPU `json:"by_step"`
}

type GateCache struct {
	Packages    int `json:"packages"`
	Uncacheable int `json:"uncacheable"`
	Tags        int `json:"tags"`
	HandListed  int `json:"hand_listed"`
	Impure      int `json:"impure"`
	Unknown     int `json:"unknown"`
}

type CacheMeasure struct {
	ByGate map[string]GateCache `json:"by_gate"`
}

type verifyLine struct {
	site    string
	outcome string
	seconds float64
}

type rusageLine struct {
	source, step, usage string
	cpu, wall, peak     float64
}

type tallyLine struct {
	gate  string
	cache GateCache
}

type t0Cycle struct {
	verifies []verifyLine
	rusage   []rusageLine
	tallies  []tallyLine
}

type t0Collector struct {
	cycleLines t0Cycle
}

func (c *t0Collector) cycle() t0Cycle { return c.cycleLines }

func (c *t0Collector) add(l signalLine) {
	switch l.Code {
	case CodeComposedVerify:
		if ms, err := strconv.ParseInt(l.Fields.MS, 10, 64); err == nil {
			c.cycleLines.verifies = append(c.cycleLines.verifies, verifyLine{l.Fields.Site, l.Fields.Outcome, float64(ms) / millisPerSecond})
		}
	case CodeTestRusage:
		c.cycleLines.rusage = append(c.cycleLines.rusage, rusageOf(l))
	case CodeScanTally:
		c.cycleLines.tallies = append(c.cycleLines.tallies, tallyOf(l))
	}
}

func number(raw string) float64 {
	v, _ := strconv.ParseFloat(raw, 64)
	return v
}

func count(raw string) int {
	v, _ := strconv.Atoi(raw)
	return v
}

func rusageOf(l signalLine) rusageLine {
	f := l.Fields
	return rusageLine{
		source: f.Source, step: f.Step, usage: f.Usage,
		cpu: number(f.UserS) + number(f.SysS), wall: number(f.WallMS) / millisPerSecond, peak: number(f.PeakRSSMB),
	}
}

func tallyOf(l signalLine) tallyLine {
	f := l.Fields
	return tallyLine{gate: f.Gate, cache: GateCache{
		Packages: count(f.Packages), Uncacheable: count(f.Uncache), Tags: count(f.UncTags),
		HandListed: count(f.UncHand), Impure: count(f.UncImpure), Unknown: count(f.UncUnknown),
	}}
}

func composedVerifyOf(cycles []windowCycle) ComposedVerify {
	cv := ComposedVerify{BySite: map[string]SiteTime{}}
	var all []float64
	bySite := map[string][]float64{}
	reds := 0
	for _, c := range cycles {
		for _, v := range c.t0.verifies {
			all = append(all, v.seconds)
			bySite[v.site] = append(bySite[v.site], v.seconds)
			switch v.outcome {
			case verifyRed:
				reds++
				cv.NPInt++
			case verifyGreen:
				cv.NPInt++
			}
		}
	}
	cv.NT = len(all)
	if cv.NPInt > 0 {
		cv.PInt = ptr(float64(reds) / float64(cv.NPInt))
	}
	cv.TP50S, cv.TP90S = percentiles(all)
	for site, v := range bySite {
		st := SiteTime{N: len(v)}
		st.TP50S, st.TP90S = percentiles(v)
		cv.BySite[site] = st
	}
	return cv
}

func percentiles(v []float64) (p50, p90 *float64) {
	if len(v) == 0 {
		return nil, nil
	}
	return ptr(percentile(v, 0.5)), ptr(percentile(v, 0.9))
}

func cpuOf(cycles []windowCycle, source string) CPUMeasure {
	m := CPUMeasure{ByStep: map[string]StepCPU{}}
	var cpu, peak float64
	for _, c := range cycles {
		for _, r := range c.t0.rusage {
			if r.source != source {
				continue
			}
			if r.usage != usageMeasured {
				m.Unavailable++
				continue
			}
			m.N++
			cpu += r.cpu
			peak = max(peak, r.peak)
			s := m.ByStep[r.step]
			s.N++
			s.CPUS += r.cpu
			s.WallS += r.wall
			m.ByStep[r.step] = s
		}
	}
	if m.N > 0 {
		m.CPUTotalS, m.PeakRSSMaxMB = ptr(cpu), ptr(peak)
	}
	return m
}

func cacheOf(cycles []windowCycle) CacheMeasure {
	m := CacheMeasure{ByGate: map[string]GateCache{}}
	for _, c := range cycles {
		for _, t := range c.t0.tallies {
			g := m.ByGate[t.gate]
			g.Packages += t.cache.Packages
			g.Uncacheable += t.cache.Uncacheable
			g.Tags += t.cache.Tags
			g.HandListed += t.cache.HandListed
			g.Impure += t.cache.Impure
			g.Unknown += t.cache.Unknown
			m.ByGate[t.gate] = g
		}
	}
	return m
}
