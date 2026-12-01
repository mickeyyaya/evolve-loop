package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

type event struct {
	Time    time.Time `json:"Time"`
	Action  string    `json:"Action"`
	Package string    `json:"Package"`
	Shard   string    `json:"Shard"`
	Test    string    `json:"Test"`
	Elapsed float64   `json:"Elapsed"`
}

type labelKey struct {
	pkg, shard string
}

func (e event) label() labelKey { return labelKey{e.Package, e.Shard} }

type duplicateLabelError struct {
	label string
}

func (e duplicateLabelError) Error() string {
	return fmt.Sprintf("the stream holds two package results for %s", e.label)
}

func parseFailureCode(err error) int {
	var duplicate duplicateLabelError
	if errors.As(err, &duplicate) {
		return 2
	}
	return 1
}

type pkgStat struct {
	Pkg             string
	Shard           string
	Start           time.Time
	Wall            float64
	AllTestsSum     float64
	SerialOnlySum   float64
	ParallelLongest float64
	NumTests        int
	SlowestTest     string
	SlowestSecs     float64
	Status          string
}

func (p pkgStat) Floor() float64 { return p.SerialOnlySum + p.ParallelLongest }

func (p pkgStat) name() string {
	if p.Shard == "" {
		return shortPkg(p.Pkg)
	}
	return shortPkg(p.Pkg) + " shard " + p.Shard
}

func (p pkgStat) Dominant() string {
	if p.ParallelLongest > p.SerialOnlySum {
		return "parallel"
	}
	return "serial"
}

type testStat struct {
	Pkg     string
	Shard   string
	Test    string
	Elapsed float64
}

type Report struct {
	Packages   []pkgStat
	Tests      []testStat
	Incomplete []string
}

func Parse(r io.Reader) (*Report, error) {
	agg := &aggregator{pkgs: map[labelKey]*pkgStat{}, paused: map[string]bool{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var e event
		if err := json.Unmarshal(line, &e); err != nil {
			continue
		}
		if err := agg.observe(e); err != nil {
			return nil, err
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan test2json stream: %w", err)
	}
	return agg.report(), nil
}

type aggregator struct {
	pkgs   map[labelKey]*pkgStat
	tests  []testStat
	paused map[string]bool
}

func (agg *aggregator) get(key labelKey) *pkgStat {
	p := agg.pkgs[key]
	if p == nil {
		p = &pkgStat{Pkg: key.pkg, Shard: key.shard}
		agg.pkgs[key] = p
	}
	return p
}

func (agg *aggregator) observe(e event) error {
	err := agg.apply(e)
	if p := agg.pkgs[e.label()]; p != nil && !e.Time.IsZero() && (p.Start.IsZero() || e.Time.Before(p.Start)) {
		p.Start = e.Time
	}
	return err
}

func (agg *aggregator) apply(e event) error {
	switch e.Action {
	case "run", "start":
		if e.Package != "" {
			agg.get(e.label())
		}
	case "pause":
		if e.Test != "" && !strings.Contains(e.Test, "/") {
			agg.paused[e.Package+"\x00"+e.Shard+"\x00"+e.Test] = true
		}
	case "pass", "fail", "skip":
		if e.Test == "" {
			p := agg.get(e.label())
			if p.Status != "" {
				return duplicateLabelError{label: p.name()}
			}
			p.Wall = e.Elapsed
			p.Status = e.Action
			return nil
		}
		if strings.Contains(e.Test, "/") {
			return nil
		}
		p := agg.get(e.label())
		p.NumTests++
		p.AllTestsSum += e.Elapsed
		key := e.Package + "\x00" + e.Shard + "\x00" + e.Test
		wasPaused := agg.paused[key]
		delete(agg.paused, key)
		if wasPaused {
			p.ParallelLongest = max(p.ParallelLongest, e.Elapsed)
		} else {
			p.SerialOnlySum += e.Elapsed
		}
		if e.Elapsed > p.SlowestSecs {
			p.SlowestSecs = e.Elapsed
			p.SlowestTest = e.Test
		}
		agg.tests = append(agg.tests, testStat{Pkg: e.Package, Shard: e.Shard, Test: e.Test, Elapsed: e.Elapsed})
	}
	return nil
}

func (agg *aggregator) report() *Report {
	rep := &Report{}
	for _, p := range agg.pkgs {
		rep.Packages = append(rep.Packages, *p)
		if p.Status == "" {
			rep.Incomplete = append(rep.Incomplete, p.name())
		}
	}
	sort.Strings(rep.Incomplete)
	sort.SliceStable(rep.Packages, func(i, j int) bool { return rep.Packages[i].Wall > rep.Packages[j].Wall })
	rep.Tests = agg.tests
	sort.SliceStable(rep.Tests, func(i, j int) bool { return rep.Tests[i].Elapsed > rep.Tests[j].Elapsed })
	return rep
}

type HostClass struct {
	OS       string `json:"os"`
	CPUs     int    `json:"cpus"`
	MemBytes uint64 `json:"mem_bytes"`
}

func readHostClass(path string) *HostClass {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec struct {
			Host *HostClass `json:"host"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err == nil && rec.Host != nil && (rec.Host.CPUs > 0 || rec.Host.MemBytes > 0 || rec.Host.OS != "") {
			return rec.Host
		}
	}
	return nil
}

type MarkdownOptions struct {
	Title         string
	Top           int
	ThresholdPkg  float64
	ThresholdTst  float64
	Budget        float64
	TimeoutMargin float64
	HasSamples    bool
	HostClass     *HostClass
}

func (rep *Report) Markdown(o MarkdownOptions) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", o.Title)
	rep.writeOverBudget(&b, o)
	rep.writeOverview(&b, o)
	rep.writeTimeoutMargin(&b, o)
	rep.writeSlowPackages(&b, o)
	rep.writeSlowestTests(&b, o)
	rep.writeOverThresholdCount(&b, o)
	return b.String()
}

func (rep *Report) writeOverview(b *strings.Builder, o MarkdownOptions) {
	var aggWall, aggSerial float64
	totalTests := 0
	for _, p := range rep.Packages {
		aggWall += p.Wall
		aggSerial += p.AllTestsSum
		totalTests += p.NumTests
	}

	fmt.Fprintf(b, "- Packages: **%d**\n", len(rep.Packages))
	fmt.Fprintf(b, "- Top-level tests: **%d**\n", totalTests)
	fmt.Fprintf(b, "- Aggregate package wall time: **%.1fs** (sum of parallel-aware per-package times)\n", aggWall)
	fmt.Fprintf(b, "- Fully-serial upper bound (Σ test elapsed): **%.1fs**\n", aggSerial)
	if o.HasSamples {
		if o.HostClass != nil && o.HostClass.CPUs > 0 {
			fmt.Fprintf(b, "- Host class: **%s, %d CPUs, %d MB RAM**\n", o.HostClass.OS, o.HostClass.CPUs, o.HostClass.MemBytes/(1<<20))
		} else {
			b.WriteString("- Host class: **not recorded**\n")
		}
	}
	b.WriteString("\n")

	if len(rep.Incomplete) > 0 {
		fmt.Fprintf(b, "> ⚠ **%d package(s) had no terminal summary** (truncated stream / panic / timeout) — their wall time is missing and they are NOT counted above: %s\n\n",
			len(rep.Incomplete), strings.Join(rep.Incomplete, ", "))
	}
}

func (rep *Report) OverBudget(limit float64) []pkgStat {
	var over []pkgStat
	if limit <= 0 {
		return over
	}
	for _, p := range rep.Packages {
		if p.Wall > limit {
			over = append(over, p)
		}
	}
	return over
}

func (rep *Report) writeOverBudget(b *strings.Builder, o MarkdownOptions) {
	if o.Budget <= 0 {
		return
	}
	fmt.Fprintf(b, "## Packages over budget (> %.1fs wall)\n\n", o.Budget)
	over := rep.OverBudget(o.Budget)
	if len(over) == 0 {
		b.WriteString("_(none)_ All packages are within the budget.\n\n")
		return
	}
	b.WriteString("| Package | Wall (s) | Over by (s) | Status |\n|---|--:|--:|---|\n")
	for _, p := range over {
		fmt.Fprintf(b, "| %s | %.2f | %.2f | %s |\n", p.name(), p.Wall, p.Wall-o.Budget, p.Status)
	}
	b.WriteString("\n")
}

func (rep *Report) writeSlowPackages(b *strings.Builder, o MarkdownOptions) {
	fmt.Fprintf(b, "## Slow packages (> %.1fs wall) — optimization targets\n\n", o.ThresholdPkg)
	flagged := 0
	b.WriteString("| Package | Wall (s) | Tests | Σall tests (s) | Serial Σ (s) | Parallel max (s) | Floor (s) | Dominant | Slowest test | Slowest (s) |\n")
	b.WriteString("|---|--:|--:|--:|--:|--:|--:|---|---|--:|\n")
	for _, p := range rep.Packages {
		if p.Wall <= o.ThresholdPkg {
			continue
		}
		flagged++
		fmt.Fprintf(b, "| %s | %.2f | %d | %.2f | %.2f | %.2f | %.2f | %s | %s | %.2f |\n",
			p.name(), p.Wall, p.NumTests, p.AllTestsSum, p.SerialOnlySum, p.ParallelLongest, p.Floor(), p.Dominant(), p.SlowestTest, p.SlowestSecs)
	}
	if flagged == 0 {
		b.WriteString("| _(none)_ | | | | | | | | | |\n")
	}
	b.WriteString("\n")
}

func (rep *Report) writeSlowestTests(b *strings.Builder, o MarkdownOptions) {
	fmt.Fprintf(b, "## Slowest %d tests\n\n", o.Top)
	b.WriteString("| Test | Package | Elapsed (s) |\n|---|---|--:|\n")
	for i, t := range rep.Tests {
		if i >= o.Top {
			break
		}
		fmt.Fprintf(b, "| %s | %s | %.2f |\n", t.Test, shortPkg(t.Pkg), t.Elapsed)
	}
	b.WriteString("\n")
}

func (rep *Report) writeOverThresholdCount(b *strings.Builder, o MarkdownOptions) {
	over := 0
	for _, t := range rep.Tests {
		if t.Elapsed > o.ThresholdTst {
			over++
		}
	}
	fmt.Fprintf(b, "_%d tests exceed the %.1fs per-test threshold._\n", over, o.ThresholdTst)
}

func shortPkg(pkg string) string {
	const prefix = "github.com/mickeyyaya/evolve-loop/go/"
	return strings.TrimPrefix(pkg, prefix)
}

const lowMarginPercent = 20

func (rep *Report) writeTimeoutMargin(b *strings.Builder, o MarkdownOptions) {
	if o.TimeoutMargin <= 0 {
		return
	}
	fmt.Fprintf(b, "## Margin against the go test timeout\n\n")
	b.WriteString("| Package | Wall (s) | Timeout (s) | Margin (s) | Margin (%) | Flag |\n|---|--:|--:|--:|--:|---|\n")
	rows := 0
	for _, p := range rep.Packages {
		if p.Status != "" {
			margin := o.TimeoutMargin - p.Wall
			flag := ""
			if margin*100 < o.TimeoutMargin*lowMarginPercent {
				flag = "LOW"
			}
			fmt.Fprintf(b, "| %s | %.2f | %.2f | %.2f | %.1f | %s |\n", p.name(), p.Wall, o.TimeoutMargin, margin, margin/o.TimeoutMargin*100, flag)
			rows++
		}
	}
	for _, name := range rep.Incomplete {
		fmt.Fprintf(b, "| %s | | %.2f | | | no terminal summary |\n", shortPkg(name), o.TimeoutMargin)
		rows++
	}
	if rows == 0 {
		b.WriteString("| _(none)_ | | | | | |\n")
	}
	b.WriteString("\n")
}
