package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/docrefs"
)

const (
	citeCheckForm   = "docs cite-check [--changed BASE] [--json] [--project-root P]"
	citeCheckUsage  = "usage: evolve " + citeCheckForm
	citeCheckPrefix = "evolve docs cite-check: "
)

type citeCheckArgs struct {
	asJSON, help bool
	changed      string
	projectRoot  string
}

type citeMissRow struct {
	Doc    string `json:"doc"`
	Line   int    `json:"line"`
	Kind   string `json:"kind"`
	Cite   string `json:"cite"`
	Reason string `json:"reason"`
}

type citeStaleRow struct {
	Doc  string `json:"doc"`
	Cite string `json:"cite"`
}

type citeCheckReport struct {
	Docs      int            `json:"docs_checked"`
	Baselined int            `json:"baselined"`
	Misses    []citeMissRow  `json:"misses"`
	Stale     []citeStaleRow `json:"stale_baseline_rows"`
}

func parseCiteCheckArgs(args []string) (citeCheckArgs, error) {
	var a citeCheckArgs
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &a.asJSON, "--help": &a.help, "-h": &a.help}).Values(map[string]*string{"--changed": &a.changed, "--project-root": &a.projectRoot}).Parse(args)
	switch {
	case err != nil:
		return a, err
	case len(operands) > 0:
		return a, fmt.Errorf("unexpected operand %q", operands[0])
	case strings.HasPrefix(a.changed, "-"):
		return a, fmt.Errorf("--changed needs a base ref, not %q", a.changed)
	}
	return a, nil
}

func runCiteCheck(args []string, stdout, stderr io.Writer) int {
	a, err := parseCiteCheckArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n%s\n", citeCheckPrefix, err, citeCheckUsage)
		return exitUsage
	}
	if a.help {
		fmt.Fprintln(stdout, citeCheckUsage)
		return 0
	}
	if a.projectRoot == "" {
		a.projectRoot = sourceRoot()
	}
	report, err := citeCheckScan(a.projectRoot, a.changed)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", citeCheckPrefix, err)
		return exitIO
	}
	if err := report.write(stdout, a.asJSON); err != nil {
		fmt.Fprintf(stderr, "%s%v\n", citeCheckPrefix, err)
		return exitIO
	}
	if len(report.Misses) > 0 || len(report.Stale) > 0 {
		return exitRefused
	}
	return 0
}

func citeCheckScan(root, changed string) (citeCheckReport, error) {
	docs, err := citeCheckDocs(root, changed)
	if err != nil {
		return citeCheckReport{}, err
	}
	misses, err := docrefs.Collect(root, docs)
	if err != nil {
		return citeCheckReport{}, err
	}
	baseline, err := docrefs.LoadBaseline(root)
	if err != nil {
		return citeCheckReport{}, err
	}
	verdict := docrefs.Judge(misses, baseline)
	if changed != "" {
		verdict = verdict.Within(docs)
	}
	report := citeCheckReport{Docs: len(docs), Baselined: verdict.Baselined, Misses: []citeMissRow{}, Stale: []citeStaleRow{}}
	for _, m := range verdict.Outside {
		report.Misses = append(report.Misses, citeMissRow{Doc: m.Doc, Line: m.Line, Kind: m.Kind, Cite: m.Cite, Reason: m.Reason})
	}
	for _, row := range verdict.Stale {
		report.Stale = append(report.Stale, citeStaleRow{Doc: row.Doc, Cite: row.Cite})
	}
	return report, nil
}

func citeCheckDocs(root, changed string) ([]string, error) {
	if changed == "" {
		return docrefs.Docs(root)
	}
	seen := map[string]bool{}
	for _, args := range [][]string{
		{"diff", "--name-only", "--relative", "--diff-filter=d", changed, "--"},
		{"ls-files", "--others", "--exclude-standard"},
	} {
		lines, err := steGitLines(root, args...)
		if err != nil {
			return nil, err
		}
		for _, rel := range lines {
			if docrefs.InScope(rel) {
				seen[rel] = true
			}
		}
	}
	docs := make([]string, 0, len(seen))
	for rel := range seen {
		docs = append(docs, rel)
	}
	sort.Strings(docs)
	return docs, nil
}

func (r citeCheckReport) write(w io.Writer, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	for _, m := range r.Misses {
		fmt.Fprintf(w, "%s:%d %s %s: %s\n", m.Doc, m.Line, m.Kind, m.Cite, m.Reason)
	}
	for _, row := range r.Stale {
		fmt.Fprintf(w, "%s: baseline row %s is stale; remove it from %s\n", row.Doc, row.Cite, docrefs.BaselineRelPath)
	}
	_, err := fmt.Fprintf(w, "cite-check: %d miss(es) outside the baseline; %d stale baseline row(s); %d baselined; %d doc(s) checked\n", len(r.Misses), len(r.Stale), r.Baselined, r.Docs)
	return err
}
