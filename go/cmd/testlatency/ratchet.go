package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	warnRatio   = 1.5
	warnMargin  = 30.0
	warnHeading = "## Packages above their recorded p90"
)

var recordClasses = map[string]bool{"small": true, "medium": true, "large": true}

type record struct {
	Class string             `json:"class"`
	P90   float64            `json:"p90"`
	CPU   map[string]float64 `json:"cpu,omitempty"`
}

const marginKey = "min_timeout_margin"

type ratchetFile struct {
	Packages         map[string]record `json:"packages"`
	MinTimeoutMargin map[string]string `json:"min_timeout_margin,omitempty"`
}

func loadRatchet(path string) (*ratchetFile, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ratchet %s: %w", path, err)
	}
	var rf ratchetFile
	if err := json.Unmarshal(body, &rf); err != nil {
		return nil, fmt.Errorf("ratchet %s: %w", path, err)
	}
	for name, rec := range rf.Packages {
		if !recordClasses[rec.Class] {
			return nil, fmt.Errorf("ratchet %s: package %s has unknown class %q", path, name, rec.Class)
		}
		if rec.P90 <= 0 {
			return nil, fmt.Errorf("ratchet %s: package %s has p90 %v, want a positive number of seconds", path, name, rec.P90)
		}
	}
	for goos, value := range rf.MinTimeoutMargin {
		if _, err := parseMargin(value); err != nil {
			return nil, fmt.Errorf("ratchet %s: %s %s: %w", path, marginKey, goos, err)
		}
	}
	return &rf, nil
}

func parseMargin(value string) (float64, error) {
	d, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%q: want a positive duration such as 10m", value)
	}
	return d.Seconds(), nil
}

func (rf *ratchetFile) marginFloor(goos string) (float64, bool) {
	value, held := rf.MinTimeoutMargin[goos]
	if !held {
		return 0, false
	}
	floor, _ := parseMargin(value)
	return floor, true
}

func (rf *ratchetFile) marginFailures(rep *Report, timeout float64, goos string) []string {
	floor, held := rf.marginFloor(goos)
	if !held {
		return nil
	}
	var out []string
	for _, p := range rep.Packages {
		if margin := timeout - p.Wall; margin < floor {
			out = append(out, fmt.Sprintf("%s leaves %.2fs of margin to the go test timeout of %.2fs, under the %.2fs that %s holds for %s%s", p.name(), margin, timeout, floor, marginKey, goos, slowestOf(rep, p.Pkg, p.Shard)))
		}
	}
	return out
}

const slowestNamed = 3

func slowestOf(rep *Report, pkg, shard string) string {
	var names []string
	for _, t := range rep.Tests {
		if t.Pkg == pkg && t.Shard == shard && len(names) < slowestNamed {
			names = append(names, fmt.Sprintf("%s (%.2fs)", t.Test, t.Elapsed))
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "; slowest tests: " + strings.Join(names, ", ")
}

func timeoutFailures(rep *Report, timeout float64) []string {
	var out []string
	for _, p := range rep.Packages {
		if p.Wall > timeout {
			out = append(out, fmt.Sprintf("%s ran %.2fs, above the go test timeout of %.2fs", p.name(), p.Wall, timeout))
		}
	}
	return out
}

func emptyShardFailures(rep *Report) []string {
	var out []string
	for _, p := range rep.Packages {
		if p.Shard != "" && p.NumTests == 0 {
			out = append(out, fmt.Sprintf("%s has no top-level test result, so its selector matches no test", p.name()))
		}
	}
	return out
}

func (rep *Report) byPackage() []pkgStat {
	var order []string
	merged := map[string]*pkgStat{}
	for _, p := range rep.Packages {
		sum, seen := merged[p.Pkg]
		if !seen {
			order = append(order, p.Pkg)
			sum = &pkgStat{Pkg: p.Pkg, Status: p.Status}
			merged[p.Pkg] = sum
		}
		sum.Wall += p.Wall
		if p.Status == "" {
			sum.Status = ""
		}
	}
	out := make([]pkgStat, 0, len(order))
	for _, pkg := range order {
		out = append(out, *merged[pkg])
	}
	return out
}

func (rf *ratchetFile) regressed(rep *Report) []pkgStat {
	var out []pkgStat
	for _, p := range rep.byPackage() {
		rec, ok := rf.Packages[shortPkg(p.Pkg)]
		if ok && p.Wall > rec.P90*warnRatio && p.Wall-rec.P90 > warnMargin {
			out = append(out, p)
		}
	}
	return out
}

func (rf *ratchetFile) writeWarnings(w io.Writer, rep *Report) {
	fmt.Fprintf(w, "\n%s\n\n", warnHeading)
	regressed := rf.regressed(rep)
	if len(regressed) == 0 {
		fmt.Fprint(w, "_(none)_\n")
		return
	}
	fmt.Fprint(w, "| Package | Recorded p90 (s) | Measured wall (s) |\n|---|--:|--:|\n")
	for _, p := range regressed {
		fmt.Fprintf(w, "| %s | %.2f | %.2f |\n", shortPkg(p.Pkg), rf.Packages[shortPkg(p.Pkg)].P90, p.Wall)
	}
}

func (rf *ratchetFile) tighten(rep *Report, usage map[string]float64, goos string) bool {
	changed := false
	for _, p := range rep.byPackage() {
		name := shortPkg(p.Pkg)
		rec, ok := rf.Packages[name]
		if ok && p.Status != "" && p.Wall > 0 && p.Wall < rec.P90 {
			rec.P90 = p.Wall
			rf.Packages[name] = rec
			changed = true
		}
	}
	for name, cpu := range usage {
		rec, ok := rf.Packages[name]
		if !ok || cpu <= 0 {
			continue
		}
		if base, seeded := rec.CPU[goos]; seeded && cpu >= base {
			continue
		}
		if rec.CPU == nil {
			rec.CPU = map[string]float64{}
		}
		rec.CPU[goos] = cpu
		rf.Packages[name] = rec
		changed = true
	}
	return changed
}

func (rf *ratchetFile) save(path string) error {
	body, err := json.MarshalIndent(rf, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(body, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func runTighten(args []string, stdin io.Reader, stderr io.Writer) int {
	fs := newFlagSet("testlatency tighten", stderr)
	path := fs.String("ratchet", "", "path of the ratchet file to lower")
	rusagePath := fs.String("rusage", "", "test-rusage.ndjson whose package CPU lowers or seeds the baseline of the OS")
	goos := fs.String("goos", runtime.GOOS, "OS name that keys the CPU baseline; the default is the host OS")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *path == "" {
		fmt.Fprintln(stderr, "testlatency: tighten needs -ratchet")
		return 2
	}
	rf, err := loadRatchet(*path)
	if err != nil {
		fmt.Fprintf(stderr, "testlatency: %v\n", err)
		return 2
	}
	var usage map[string]float64
	if *rusagePath != "" {
		if usage, err = loadRusage(*rusagePath); err != nil {
			fmt.Fprintf(stderr, "testlatency: %v\n", err)
			return 2
		}
	}
	rep, err := Parse(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "testlatency: %v\n", err)
		return parseFailureCode(err)
	}
	if rf.tighten(rep, usage, *goos) {
		if err := rf.save(*path); err != nil {
			fmt.Fprintf(stderr, "testlatency: %v\n", err)
			return 2
		}
	}
	return 0
}

type ratchetGate struct {
	rf      *ratchetFile
	timeout float64
	usage   map[string]float64
	step    stepWindow
}

func loadGate(o options, stderr io.Writer) (*ratchetGate, bool) {
	if o.ratchetPath == "" {
		return nil, true
	}
	timeout, err := parseTimeout(o.testTimeout)
	var step stepWindow
	if err == nil {
		step, err = stepFlags{limit: o.stepLimit, start: o.stepStart}.parse()
	}
	if err == nil && o.rusagePath == "" {
		err = fmt.Errorf("-ratchet needs -rusage")
	}
	var rf *ratchetFile
	if err == nil {
		rf, err = loadRatchet(o.ratchetPath)
	}
	var usage map[string]float64
	if err == nil {
		usage, err = loadRusage(o.rusagePath)
	}
	if err != nil {
		fmt.Fprintf(stderr, "testlatency: %v\n", err)
		return nil, false
	}
	return &ratchetGate{rf: rf, timeout: timeout, usage: usage, step: step}, true
}

func (g *ratchetGate) failed(stdout, stderr io.Writer, rep *Report) bool {
	if g == nil {
		return false
	}
	g.rf.writeWarnings(stdout, rep)
	verdicts := g.rf.judgeCPU(g.usage, runtime.GOOS)
	writeCPUSection(stdout, verdicts)
	failures := append(timeoutFailures(rep, g.timeout), cpuFailures(verdicts)...)
	failures = append(failures, g.rf.marginFailures(rep, g.timeout, runtime.GOOS)...)
	failures = append(failures, emptyShardFailures(rep)...)
	failures = append(failures, g.chainFailures(rep, runtime.GOOS)...)
	if len(failures) > 0 {
		fmt.Fprint(stderr, sortedFailures(failures))
	}
	return len(failures) > 0
}

func parseTimeout(raw string) (float64, error) {
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("-test-timeout %q: want a positive duration", raw)
	}
	return d.Seconds(), nil
}

func sortedFailures(failures []string) string {
	sort.Strings(failures)
	return strings.Join(failures, "\n") + "\n"
}
