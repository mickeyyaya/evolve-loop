package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phaseintegrity"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfsha"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/pkg/version"
)

var (
	resetSHARunningFn = selfsha.Running
	resetSHACommitFn  = version.Commit
	resetSHARepinFn   = phaseintegrity.RepinShipSHA
	resetSHAGetwd     = os.Getwd
	resetSHAAbsRoot   = paths.AbsoluteRoot
)

func runResetSHA(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evolve reset-sha", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var projectRoot string
	var operator bool
	fs.StringVar(&projectRoot, "project-root", "", "project root (default: $EVOLVE_PROJECT_ROOT or cwd)")
	fs.BoolVar(&operator, "operator", false, "authorize the re-pin even when build-commit provenance is unverifiable")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	absRoot, err := resetSHAProjectRoot(projectRoot, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "evolve reset-sha: %v\n", err)
		return 1
	}

	runningSHA, err := resetSHARunningFn()
	if err != nil {
		fmt.Fprintf(stderr, "evolve reset-sha: hash running binary: %v\n", err)
		return 1
	}
	commit := resetSHACommitFn()

	prov := func(c string) bool {
		if c == "" {
			return false
		}
		return sysexec.Command(context.Background(), "git", "-C", absRoot, "merge-base", "--is-ancestor", c, "HEAD").Run() == nil
	}

	statePath := filepath.Join(absRoot, ".evolve", "state.json")
	res, err := resetSHARepinFn(statePath, runningSHA, commit, "", prov, operator)
	if err != nil {
		fmt.Fprintf(stderr, "evolve reset-sha: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "reset-sha: re-pinned expected_ship_sha %.12s -> %.12s (authorized: %s)\n",
		res.OldSHA, res.NewSHA, res.Authorized)
	return 0
}

func resetSHAProjectRoot(projectRoot string, stderr io.Writer) (string, error) {
	if projectRoot == "" {
		projectRoot = os.Getenv("EVOLVE_PROJECT_ROOT")
	}
	if projectRoot == "" {
		cwd, err := resetSHAGetwd()
		if err != nil {
			return "", fmt.Errorf("cwd: %w", err)
		}
		projectRoot = cwd
	}
	return resetSHAAbsRoot("--project-root", projectRoot, func(m string) {
		fmt.Fprintf(stderr, "evolve reset-sha: WARN: %s\n", m)
	}), nil
}

func init() {
	registerVerb(subcommand{Name: "reset-sha", Summary: "Re-pin the ship-gate binary SHA to the running binary (provenance-gated)", Group: "ship", Run: runResetSHA})
}
