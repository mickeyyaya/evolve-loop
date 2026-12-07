package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/acsrunner"
	"github.com/mickeyyaya/evolve-loop/go/internal/acssuite"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

var (
	acsRunMarshalIndent = json.MarshalIndent
	evolveDirAbs        = filepath.Abs
)

func resolveACSSuiteRoot(evolveDir string, cycle int) string {
	path := filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", cycle), "cycle-state.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var state struct {
		ActiveWorktree string `json:"active_worktree"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return ""
	}
	return state.ActiveWorktree
}

func suiteProjectRoot(evolveDir string, cycle int, root string) string {
	p, err := resolveSuiteProjectRoot(evolveDir, cycle, root)
	if err != nil {
		return mainProjectRoot(root)
	}
	return p
}

func resolveSuiteProjectRoot(evolveDir string, cycle int, root string) (string, error) {
	if cycle <= 0 {
		return mainProjectRoot(root), nil
	}
	if abs, err := evolveDirAbs(evolveDir); err == nil {
		if hasCycleStateDir(abs, cycle) {
			return filepath.Dir(abs), nil
		}
	}
	if root == "" {
		return "", nil
	}
	out, err := sysexec.Command(context.Background(), "git", "-C", root, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return mainProjectRoot(root), nil
	}
	roots := parseNonBareWorktrees(string(out))
	for _, wt := range roots {
		if hasCycleStateDir(filepath.Join(wt, ".evolve"), cycle) {
			return wt, nil
		}
	}
	checked := "(none)"
	if len(roots) > 0 {
		checked = strings.Join(roots, ", ")
	}
	return "", fmt.Errorf("no worktree holds cycle %d state (.evolve/runs/cycle-%d/cycle-state.json); checked roots: %s", cycle, cycle, checked)
}

func hasCycleStateDir(evolveDir string, cycle int) bool {
	state := filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", cycle), "cycle-state.json")
	info, err := os.Stat(state)
	return err == nil && !info.IsDir()
}

func parseNonBareWorktrees(porcelain string) []string {
	var roots []string
	var cur string
	var skip bool
	flush := func() {
		if cur != "" && !skip {
			roots = append(roots, cur)
		}
		cur = ""
		skip = false
	}
	for _, line := range strings.Split(porcelain, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			flush()
			continue
		}
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			flush()
			cur = p
			continue
		}
		if line == "bare" || line == "prunable" || strings.HasPrefix(line, "prunable ") {
			skip = true
		}
	}
	flush()
	return roots
}

func mainProjectRoot(dir string) string {
	out, err := sysexec.Command(context.Background(), "git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return dir
	}
	gitCommon := strings.TrimSpace(string(out))
	if gitCommon == "" {
		return dir
	}
	return filepath.Dir(gitCommon)
}

func runACS(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "evolve acs: missing subcommand (try: run|suite|tia-report)")
		return 10
	}
	switch args[0] {
	case "run":
		return runACSRun(args[1:], stdout, stderr)
	case "suite":
		return runACSSuite(args[1:], stdout, stderr)
	case "tia-report":
		return runACSTIAReport(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "evolve acs: unknown subcommand %q\n", args[0])
		return 10
	}
}

func runACSSuite(args []string, stdout, stderr io.Writer) int {
	const name = "evolve acs suite"
	f := acsFlags{}
	fs := f.flagSet(name, stderr)
	fs.StringVar(&f.root, "root", ".", "repo root (the Go module's parent)")
	if err := fs.Parse(args); err != nil {
		return 10
	}
	f, ok := f.resolved(name, stderr)
	if !ok {
		return 10
	}
	if f.root == "." {
		if resolved := resolveACSSuiteRoot(f.evolveDir, f.cycle); resolved != "" {
			f.root = resolved
		}
	}
	projectRoot, err := resolveSuiteProjectRoot(f.evolveDir, f.cycle, f.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	signals := acsSeatSignals(projectRoot, f.cycle)
	defer signals.Flush()
	claim := verifylock.WithCaller(context.Background(), signalcenter.LockCallerSeat, "")
	v, err := acssuite.Run(acssuite.Options{Root: f.root, ProjectRoot: projectRoot, Cycle: f.cycle, Signals: signals, Context: claim})
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	printACSSuiteVerdict(stdout, v)
	if f.writeJSON {
		dst, wErr := acssuite.WriteVerdict(f.evolveDir, v)
		if wErr != nil {
			fmt.Fprintf(stderr, "%s: write verdict: %v\n", name, wErr)
			return 1
		}
		fmt.Fprintf(stderr, "[acs suite] verdict written to %s\n", dst)
	}
	if v.RedCount > 0 {
		return 2
	}
	return 0
}

func acsSeatSignals(projectRoot string, cycle int) *signalcenter.Center {
	if projectRoot == "" || cycle <= 0 {
		return nil
	}
	return signalcenter.NewWorkspace(paths.RunWorkspace(projectRoot, cycle))
}

type acsFlags struct {
	cycle     int
	root      string
	evolveDir string
	writeJSON bool
}

func (f *acsFlags) flagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.IntVar(&f.cycle, "cycle", 0, "cycle number (required)")
	fs.StringVar(&f.evolveDir, "evolve-dir", ".evolve", "path to an existing .evolve/ state directory")
	fs.BoolVar(&f.writeJSON, "json", true, "write acs-verdict.json (default true)")
	return fs
}

func (f acsFlags) resolved(name string, stderr io.Writer) (acsFlags, bool) {
	if f.cycle <= 0 {
		fmt.Fprintf(stderr, "%s: --cycle is required (must be >0)\n", name)
		return f, false
	}
	evolveDir, err := existingEvolveDir(f.evolveDir)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return f, false
	}
	f.evolveDir = evolveDir
	return f, true
}

func existingEvolveDir(evolveDir string) (string, error) {
	abs, err := evolveDirAbs(evolveDir)
	if err != nil {
		return "", fmt.Errorf("--evolve-dir %q: %w", evolveDir, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("--evolve-dir %s: %w; run from the project root or pass --evolve-dir <project>/.evolve", abs, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("--evolve-dir %s is not a directory; pass --evolve-dir <project>/.evolve", abs)
	}
	return abs, nil
}

func printACSSuiteVerdict(stdout io.Writer, v acssuite.Verdict) {
	fmt.Fprintf(stdout, "[acs suite] cycle=%d verdict=%s green=%d red=%d skip=%d total=%d (cycle=%d regression=%d red-team=%d)\n",
		v.Cycle, v.Verdict, v.GreenCount, v.RedCount, v.SkipCount, v.PredicateSuite.Total,
		v.PredicateSuite.ThisCycleCount, v.PredicateSuite.RegressionSuiteCount, v.PredicateSuite.RedTeamCount)
	for _, r := range v.Results {
		if r.ResultStr == "red" {
			fmt.Fprintf(stdout, "  RED %s (exit=%d)\n", r.ACID, r.ExitCode)
		}
	}
}

func runACSRun(args []string, stdout, stderr io.Writer) int {
	const name = "evolve acs run"
	f := acsFlags{}
	fs := f.flagSet(name, stderr)
	if err := fs.Parse(args); err != nil {
		return 10
	}
	if f.cycle > 0 && fs.NArg() != 1 {
		fmt.Fprintf(stderr, "%s: usage: evolve acs run --cycle N <pkg>\n", name)
		return 10
	}
	f, ok := f.resolved(name, stderr)
	if !ok {
		return 10
	}
	v, runErr := acsrunner.Run(context.Background(), f.cycle, fs.Arg(0))
	if runErr != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, runErr)
	}
	buf, mErr := acsRunMarshalIndent(v, "", "  ")
	if mErr != nil {
		fmt.Fprintf(stderr, "%s: marshal: %v\n", name, mErr)
		return 1
	}
	fmt.Fprintf(stdout, "%s\n", buf)
	if f.writeJSON {
		dst, wErr := acsrunner.WriteVerdict(f.evolveDir, v)
		if wErr != nil {
			fmt.Fprintf(stderr, "%s: write verdict: %v\n", name, wErr)
			return 1
		}
		fmt.Fprintf(stderr, "[acs] verdict written to %s (red=%d/%d)\n", dst, v.RedCount, v.Total)
	}
	switch {
	case runErr != nil:
		return 1
	case v.RedCount > 0:
		return 2
	}
	return 0
}

func init() {
	registerVerb(subcommand{Name: "acs", Summary: "Run ACS predicates", Group: "check", Run: runACS})
}
