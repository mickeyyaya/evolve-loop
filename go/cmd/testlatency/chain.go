package main

import (
	"fmt"
	"strings"
	"time"
)

type stepFlags struct {
	limit, start string
}

type stepWindow struct {
	limit float64
	start time.Time
}

func (f stepFlags) parse() (stepWindow, error) {
	var w stepWindow
	if strings.TrimSpace(f.limit) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(f.limit))
		if err != nil || d <= 0 {
			return stepWindow{}, fmt.Errorf("-step-limit %q: want a positive duration such as 45m", f.limit)
		}
		w.limit = d.Seconds()
	}
	if strings.TrimSpace(f.start) != "" {
		start, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(f.start))
		if err != nil {
			return stepWindow{}, fmt.Errorf("-step-start %q: want a UTC time such as 2026-12-01T00:00:00Z", f.start)
		}
		w.start = start
	}
	return w, nil
}

func shardedLabels(rep *Report) []pkgStat {
	var out []pkgStat
	for _, p := range rep.Packages {
		if p.Shard != "" {
			out = append(out, p)
		}
	}
	return out
}

func (g *ratchetGate) requireChainInputs(rep *Report) error {
	if g == nil {
		return nil
	}
	labels := shardedLabels(rep)
	if len(labels) == 0 {
		return nil
	}
	if g.step.limit <= 0 || g.step.start.IsZero() {
		return fmt.Errorf("the stream holds a sharded package, and the chain checks need -step-limit and -step-start")
	}
	for _, p := range labels {
		if p.Start.IsZero() {
			return fmt.Errorf("%s has no event Time, so the chain check cannot find its start", p.name())
		}
	}
	return nil
}

func (g *ratchetGate) chainFailures(rep *Report, goos string) []string {
	step, timeout := g.step, g.timeout
	if step.limit <= 0 {
		return nil
	}
	floor, _ := g.rf.marginFloor(goos)
	sums := map[string]float64{}
	counts := map[string]int{}
	var order []string
	for _, p := range shardedLabels(rep) {
		if _, seen := sums[p.Pkg]; !seen {
			order = append(order, p.Pkg)
		}
		sums[p.Pkg] += p.Wall
		counts[p.Pkg]++
	}
	var out []string
	for _, pkg := range order {
		if left := step.limit - sums[pkg]; left < floor {
			out = append(out, fmt.Sprintf("%s chain of %d shards ran %.2fs, leaving %.2fs to the step limit of %.2fs, under the %.2fs that %s holds for %s", shortPkg(pkg), counts[pkg], sums[pkg], left, step.limit, floor, marginKey, goos))
		}
	}
	for _, p := range shardedLabels(rep) {
		offset := p.Start.Sub(step.start).Seconds()
		if offset+timeout >= step.limit {
			out = append(out, fmt.Sprintf("%s starts %.2fs after the step start, and its go test timeout of %.2fs does not end before the step limit of %.2fs", p.name(), offset, timeout, step.limit))
		}
	}
	return out
}
