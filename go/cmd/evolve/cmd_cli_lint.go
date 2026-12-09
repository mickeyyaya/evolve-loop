package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/clilint"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
)

const cliLintUsage = "usage: evolve cli lint [--json] [--project-root P]"

const cliLintExitIO = 2

func cliLintVerb(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evolve cli lint", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("project-root", ".", "project root that holds the reference and the baseline")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, cliLintUsage)
			fs.SetOutput(stdout)
			fs.PrintDefaults()
			return 0
		}
		fmt.Fprintf(stderr, "evolve cli lint: %v (%s)\n", err, cliLintUsage)
		return cliExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "evolve cli lint: unexpected argument %q (%s)\n", fs.Arg(0), cliLintUsage)
		return cliExitUsage
	}
	projectRoot := paths.AbsoluteRoot("--project-root", *root, nil)
	in, err := cliLintInput(projectRoot)
	if err != nil {
		fmt.Fprintf(stderr, "evolve cli lint: %v\n", err)
		return cliLintExitIO
	}
	report := clilint.Lint(in)
	printCLILintReport(report, *asJSON, stdout)
	if report.Failed() {
		return 1
	}
	return 0
}

func cliLintInput(projectRoot string) (clilint.Input, error) {
	reference, err := os.ReadFile(filepath.Join(projectRoot, clilint.ReferenceRel))
	if err != nil {
		return clilint.Input{}, fmt.Errorf("read the command reference: %w", err)
	}
	baseline, err := clilint.LoadBaseline(filepath.Join(projectRoot, clilint.BaselineRel))
	if err != nil {
		return clilint.Input{}, err
	}
	verbs := make([]clilint.Verb, 0, len(helpRegistry))
	for _, c := range helpRegistry {
		if c.Successor == "" {
			verbs = append(verbs, clilint.Verb{Name: c.Name, Summary: c.Summary})
		}
	}
	return clilint.Input{Verbs: verbs, Help: usage, Reference: string(reference), Baseline: baseline}, nil
}

func printCLILintReport(report clilint.Report, asJSON bool, stdout io.Writer) {
	if asJSON {
		body, _ := json.MarshalIndent(report, "", "  ")
		fmt.Fprintln(stdout, string(body))
		return
	}
	fresh := 0
	for _, f := range report.Findings {
		mark := "NEW"
		if f.Baselined {
			mark = "baselined"
		} else {
			fresh++
		}
		fmt.Fprintf(stdout, "%s %s %s: %s (fix: %s)\n", mark, f.Rule, f.Verb, f.Message, f.Fix)
	}
	fmt.Fprintf(stdout, "evolve cli lint: %d findings, %d new\n", len(report.Findings), fresh)
}
