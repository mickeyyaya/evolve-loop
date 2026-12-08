package gccmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func runGCCheck(args []string, stdout, stderr io.Writer, deps Deps) int {
	return runGCCheckWith(args, deps.getwd, filepath.Abs, stdout, stderr, deps)
}

func runGCCheckWith(args []string, getwdFn func() (string, error), abs func(string) (string, error), stdout, stderr io.Writer, deps Deps) int {
	fs := flag.NewFlagSet("evolve gc check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectRoot := fs.String("project-root", "", "repository root `dir` to check")
	only := fs.String("only", "", "run only one check from the registry")
	asJSON := fs.Bool("json", false, "print the check report as JSON")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "evolve gc check: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	checks, err := gc.SelectChecks(*only)
	if err != nil {
		fmt.Fprintf(stderr, "evolve gc check: %v\n", err)
		return exitUsage
	}
	root := *projectRoot
	if root == "" {
		cwd, err := getwdFn()
		if err != nil {
			fmt.Fprintf(stderr, "evolve gc check: no --project-root and cwd is unreadable: %v\n", err)
			return exitFailed
		}
		root = cwd
	}
	r := newGCRun(context.Background(), true, io.Discard, stderr, deps)
	r.abs = abs
	resolved, pol, _, ok := r.loadFullPolicy(root)
	if !ok {
		return exitFailed
	}
	report, err := gc.RunChecks(context.Background(), r.checkContext(resolved, pol, deps), checks)
	if err != nil {
		fmt.Fprintf(stderr, "evolve gc check: %v\n", err)
		return exitFailed
	}
	return printGCCheckReport(report, *asJSON, stdout, stderr, deps)
}

func (r gcRun) checkContext(resolved string, pol policy.Policy, deps Deps) gc.CheckContext {
	gcPol := Block(pol)
	evolveDir := filepath.Join(resolved, ".evolve")
	return gc.CheckContext{
		ProjectRoot: resolved,
		EvolveDir:   evolveDir,
		Policy:      gcPol,
		Worktrees:   deps.worktreeGCOptions(resolved, evolveDir, gcPol.Worktrees, io.Discard),
		Processes:   r.processSource(resolved, gcPol.TempTTLHours),
		GoCache:     r.goCacheSource(),
		TempRoot:    r.tempRoot,
	}
}

func printGCCheckReport(report gc.CheckReport, asJSON bool, stdout, stderr io.Writer, deps Deps) int {
	if asJSON {
		return deps.printVerbJSON("gc check", report, stdout, stderr)
	}
	for _, c := range report.Checks {
		fmt.Fprintf(stdout, "check %s: %d item(s)\n", c.Name, len(c.Items))
		for _, it := range c.Items {
			fmt.Fprintf(stdout, "  %s %s [rule=%s] (%s)\n", strings.ToUpper(it.Action), it.Subject, it.Rule, it.Evidence)
		}
	}
	return exitOK
}

func (r gcRun) goCacheSource() gc.GoCacheSource {
	dir, err := gcGoCacheDir(r.ctx)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc check: go build cache check skipped: %v\n", err)
		return gc.GoCacheSource{}
	}
	return gc.GoCacheSource{Dir: dir}
}
