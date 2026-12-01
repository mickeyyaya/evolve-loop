package landcmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/citelemetry"
	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
	"github.com/mickeyyaya/evolve-loop/go/internal/coversplit"
	"github.com/mickeyyaya/evolve-loop/go/internal/runnerroute"
)

const (
	ciRunnerSharePrefix = "evolve ci runner-share: "
	cpuDecimals         = 100
	shareDecimals       = 1000
)

var errRunnerShareUsage = errors.New("want --rusage <file> and no operand")

type runnerShareArgs struct {
	rusage, darwinSet, coverSplit, projectRoot string
	asJSON                                     bool
}

type runnerShareReport struct {
	runnerroute.Share
	CPUShare map[runnerroute.Route]float64 `json:"cpu_share"`
}

func parseRunnerShareArgs(args []string) (runnerShareArgs, error) {
	var a runnerShareArgs
	operands, err := cmdutil.Flags().
		Bools(map[string]*bool{"--json": &a.asJSON}).
		Values(map[string]*string{
			"--rusage":       &a.rusage,
			"--darwin-set":   &a.darwinSet,
			"--cover-split":  &a.coverSplit,
			"--project-root": &a.projectRoot,
		}).
		Parse(args)
	if err == nil && (a.rusage == "" || len(operands) != 0) {
		err = errRunnerShareUsage
	}
	return a, err
}

func runCIRunnerShare(args []string, stdout, stderr io.Writer, deps Deps) int {
	a, err := parseRunnerShareArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n%s\n", ciRunnerSharePrefix, err, ciUsage)
		return exitUsage
	}
	report, err := buildRunnerShare(a, deps, stderr)
	if err == nil {
		err = writeRunnerShare(stdout, report, a.asJSON)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", ciRunnerSharePrefix, err)
		return exitIO
	}
	return 0
}

func buildRunnerShare(a runnerShareArgs, deps Deps, stderr io.Writer) (runnerShareReport, error) {
	sets, err := loadRouteSets(a, deps, stderr)
	if err != nil {
		return runnerShareReport{}, err
	}
	data, err := os.ReadFile(a.rusage)
	if err != nil {
		return runnerShareReport{}, err
	}
	lines, err := citelemetry.DecodeRusage(data)
	if err != nil {
		return runnerShareReport{}, fmt.Errorf("%s: %w", a.rusage, err)
	}
	runs := map[string][]runnerroute.Usage{}
	var decisions []runnerroute.Decision
	for _, l := range lines {
		if _, seen := runs[l.Package]; !seen {
			decisions = append(decisions, runnerroute.Classify(l.Package, sets))
		}
		runs[l.Package] = append(runs[l.Package], runnerroute.Usage{
			CPUSeconds:  l.UserS + l.SystemS,
			WallSeconds: l.WallS,
			Unavailable: l.Unavailable(),
		})
	}
	return roundedReport(runnerroute.Summarize(decisions, runs, sets)), nil
}

func loadRouteSets(a runnerShareArgs, deps Deps, stderr io.Writer) (runnerroute.Sets, error) {
	darwinPath, splitPath := a.darwinSet, a.coverSplit
	if darwinPath == "" || splitPath == "" {
		root, err := deps.resolveRoot(a.projectRoot, stderr)
		if err != nil {
			return runnerroute.Sets{}, err
		}
		darwinPath = pathOr(darwinPath, filepath.Join(root, ciModuleDir, ciparity.DarwinSetFile))
		splitPath = pathOr(splitPath, filepath.Join(root, ciModuleDir, coversplit.File))
	}
	darwin, err := readDarwinSet(darwinPath)
	if err != nil {
		return runnerroute.Sets{}, err
	}
	splits, err := readCoverSplits(splitPath)
	if errors.Is(err, fs.ErrNotExist) && a.coverSplit == "" {
		splits, err = nil, nil
	}
	if err != nil {
		return runnerroute.Sets{}, err
	}
	return runnerroute.Sets{Darwin: darwin, Splits: splits}, nil
}

func pathOr(given, fallback string) string {
	if given != "" {
		return given
	}
	return fallback
}

func readDarwinSet(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	set, err := covchanged.ParsePackageSet(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return set, nil
}

func readCoverSplits(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	splits, err := coversplit.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	targets := map[string]string{}
	for _, s := range splits {
		targets[strings.TrimPrefix(s.Package, "./")] = strings.TrimPrefix(s.Target, "./")
	}
	return targets, nil
}

func roundedReport(share runnerroute.Share) runnerShareReport {
	report := runnerShareReport{CPUShare: map[runnerroute.Route]float64{}}
	report.Share = share
	report.CPU = map[runnerroute.Route]float64{}
	report.Wall = map[runnerroute.Route]float64{}
	for _, r := range runnerroute.Routes() {
		report.CPU[r] = roundTo(share.CPU[r], cpuDecimals)
		report.Wall[r] = roundTo(share.Wall[r], cpuDecimals)
		report.CPUShare[r] = roundTo(share.CPUShare(r), shareDecimals)
	}
	return report
}

func roundTo(v, scale float64) float64 { return math.Round(v*scale) / scale }

func writeRunnerShare(w io.Writer, r runnerShareReport, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	var b strings.Builder
	b.WriteString("route\tpackages\truns\tcpu_s\twall_s\tunavailable\tcpu_share\n")
	for _, route := range runnerroute.Routes() {
		fmt.Fprintf(&b, "%s\t%d\t%d\t%.2f\t%.2f\t%d\t%.3f\n", route,
			r.Packages[route], r.Runs[route], r.CPU[route], r.Wall[route], r.Unavailable[route], r.CPUShare[route])
	}
	b.WriteString("each line of the stream is one run; the share covers every tier in the stream\n")
	if n := r.Unavailable[runnerroute.RouteMac] + r.Unavailable[runnerroute.RouteLinux]; n > 0 {
		fmt.Fprintf(&b, "warning: %d line(s) carry the note %q and count as 0 CPU\n", n, citelemetry.UnavailableNote)
	}
	for _, dir := range r.Absent {
		fmt.Fprintf(&b, "absent from the stream: %s\n", dir)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
