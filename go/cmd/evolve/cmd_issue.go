package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/testrefs"
)

const issueUsage = `Usage:
  evolve issue evidence add [--project-root P] <incident-id> <source-file>
  evolve issue check [--project-root P] [<incident-id>]
  evolve issue render [--project-root P] <incident-id>
  evolve issue list [--project-root P] [--status S] [--code C] [--json]
` + retroUsage + "\n" + proveUsage + "\n" + restartUsage

func runIssue(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	switch {
	case len(args) >= 2 && args[0] == "evidence" && args[1] == "add":
		return runIssueEvidenceAdd(args[2:], stdout, stderr)
	case len(args) >= 1 && args[0] == "check":
		return runIssueCheck(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "render":
		return runIssueRender(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "list":
		return runIssueList(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "retro":
		return runIssueRetro(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "prove":
		return runIssueProve(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "restart-check":
		return runIssueRestartCheck(args[1:], stdout, stderr)
	}
	fmt.Fprintln(stderr, "evolve issue: expected `evidence add`, `check`, `render`, `list`, `retro`, `prove`, or `restart-check`\n"+issueUsage)
	return 10
}

func runIssueRender(args []string, stdout, stderr io.Writer) int {
	root, rest, ok := issueFlags("evolve issue render", args, stderr)
	if !ok || len(rest) != 1 {
		fmt.Fprintln(stderr, issueUsage)
		return 10
	}
	id := rest[0]
	if !incidentkb.ValidID(id) {
		fmt.Fprintf(stderr, "evolve issue render: incident id %q must look like yyyy-mm-dd-slug\n", id)
		return 1
	}
	path := incidentkb.RecordPath(root, id)
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue render: %v\n", err)
		return 1
	}
	rendered, err := incidentkb.RenderFor(id, raw)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue render: %s: %v\n", id, err)
		return 1
	}
	if !bytes.Equal(rendered, raw) {
		if err := atomicwrite.Bytes(path, rendered); err != nil {
			fmt.Fprintf(stderr, "evolve issue render: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "rendered %s\n", id)
	return 0
}

func issueFlags(name string, args []string, stderr io.Writer) (root string, rest []string, ok bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectRoot := fs.String("project-root", ".", "repository root holding knowledge-base/incidents/")
	if fs.Parse(args) != nil {
		return "", nil, false
	}
	return *projectRoot, fs.Args(), true
}

func runIssueEvidenceAdd(args []string, stdout, stderr io.Writer) int {
	root, rest, ok := issueFlags("evolve issue evidence add", args, stderr)
	if !ok || len(rest) != 2 {
		fmt.Fprintln(stderr, issueUsage)
		return 10
	}
	pol := policy.LoadOrDefaults(filepath.Join(root, ".evolve", "policy.json"), stderr)
	lim := incidentbundle.Limits{
		BudgetBytes:     pol.IncidentEvidenceBudgetBytes(),
		SourceCapBytes:  pol.IncidentEvidenceSourceCapBytes(),
		ArchiveCapBytes: pol.IncidentEvidenceArchiveCapBytes(),
	}
	res, err := incidentbundle.Add(root, rest[0], rest[1], lim, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue evidence add: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "evidence %s %s state=%s redactions=%d\n", rest[0], res.Entry.ID, res.Entry.State, res.Entry.Redactions)
	for _, d := range res.Demotions {
		fmt.Fprintf(stdout, "demote %s %s from=%s to=%s\n", rest[0], d.ID, d.From, d.To)
	}
	return 0
}

func runIssueCheck(args []string, stdout, stderr io.Writer) int {
	root, rest, ok := issueFlags("evolve issue check", args, stderr)
	if !ok || len(rest) > 1 {
		fmt.Fprintln(stderr, issueUsage)
		return 10
	}
	results, legacy, err := issueCheckResults(root, rest)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue check: %v\n", err)
		return 1
	}
	return printIssueCheck(results, legacy, stdout, stderr)
}

func issueCheckResults(root string, ids []string) (map[string][]string, []string, error) {
	resolver := buildIncidentResolver(root)
	if len(ids) == 0 {
		bundleRes, err := incidentbundle.CheckAll(root)
		if err != nil {
			return nil, nil, err
		}
		kbReport, err := incidentkb.CheckAllWith(root, resolver)
		if err != nil {
			return nil, nil, err
		}
		merged := make(map[string][]string, len(bundleRes)+len(kbReport.Problems))
		for id, probs := range bundleRes {
			merged[id] = append(merged[id], probs...)
		}
		for id, probs := range kbReport.Problems {
			merged[id] = append(merged[id], probs...)
		}
		return merged, kbReport.Legacy, nil
	}
	return issueCheckOne(root, ids[0], resolver)
}

func issueCheckOne(root, id string, resolver incidentkb.Resolver) (map[string][]string, []string, error) {
	bundleProbs, bundleErr := incidentbundle.Check(root, id)
	kbProbs, kbLegacy, kbErr := incidentkb.CheckWith(root, id, resolver)
	if bundleErr != nil && !errors.Is(bundleErr, os.ErrNotExist) {
		return nil, nil, bundleErr
	}
	if bundleErr != nil && kbErr != nil {
		return nil, nil, bundleErr
	}
	if kbLegacy && errors.Is(bundleErr, os.ErrNotExist) {
		return map[string][]string{}, []string{id}, nil
	}
	merged := append([]string{}, bundleProbs...)
	merged = append(merged, kbProbs...)
	return map[string][]string{id: merged}, nil, nil
}

var inboxTimestampRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:T\d{2}-\d{2}-\d{2}Z)?$`)

func buildIncidentResolver(root string) incidentkb.Resolver {
	var (
		testsOnce sync.Once
		defined   []string
		testsErr  error
		itemsOnce sync.Once
		inboxJSON []string
	)
	return incidentkb.Resolver{
		Commit: func(sha string) bool {
			if sha == "" || strings.HasPrefix(sha, "-") {
				return false
			}
			_, _, code, err := gitexec.Default(root).Capture(context.Background(), "cat-file", "-e", sha+"^{commit}")
			return err == nil && code == 0
		},
		PR: func(n int) bool {
			if n <= 0 {
				return false
			}
			needle := fmt.Sprintf("#%d", n)
			out, _, code, err := gitexec.Default(root).Capture(context.Background(), "log", "--all", "--fixed-strings", "--grep="+needle, "--format=%B")
			if err != nil || code != 0 {
				return false
			}
			re := regexp.MustCompile(fmt.Sprintf(`(^|[^0-9])#%d([^0-9]|$)`, n))
			return re.MatchString(out)
		},
		Test: func(name string) bool {
			testsOnce.Do(func() {
				defined, testsErr = testrefs.Defined(filepath.Join(root, "go"))
			})
			if testsErr != nil {
				return false
			}
			return resolveTestName(defined, name)
		},
		Item: func(slug string) bool {
			if slug == "" {
				return false
			}
			itemsOnce.Do(func() {
				inboxJSON = collectInboxFileNames(filepath.Join(root, ".evolve", "inbox"))
			})
			return inboxHasSlug(inboxJSON, slug)
		},
	}
}

func resolveTestName(defined []string, name string) bool {
	if prefix, ok := strings.CutSuffix(name, "*"); ok {
		i := sort.SearchStrings(defined, prefix)
		return i < len(defined) && strings.HasPrefix(defined[i], prefix)
	}
	if strings.HasSuffix(name, "_") {
		i := sort.SearchStrings(defined, name)
		return i < len(defined) && strings.HasPrefix(defined[i], name)
	}
	i := sort.SearchStrings(defined, name)
	return i < len(defined) && defined[i] == name
}

func collectInboxFileNames(dir string) []string {
	var names []string
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		names = append(names, d.Name())
		return nil
	})
	return names
}

func inboxHasSlug(names []string, slug string) bool {
	exact := slug + ".json"
	suffixed := "-" + exact
	for _, name := range names {
		if name == exact {
			return true
		}
		if prefix, ok := strings.CutSuffix(name, suffixed); ok && inboxTimestampRE.MatchString(prefix) {
			return true
		}
	}
	return false
}

func printIssueCheck(results map[string][]string, legacy []string, stdout, stderr io.Writer) int {
	for _, id := range legacy {
		fmt.Fprintf(stdout, "legacy %s\n", id)
	}
	ids := make([]string, 0, len(results))
	for id := range results {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	failed := 0
	for _, id := range ids {
		if len(results[id]) == 0 {
			fmt.Fprintf(stdout, "ok %s\n", id)
			continue
		}
		failed++
		for _, p := range results[id] {
			fmt.Fprintf(stderr, "FAIL %s: %s\n", id, p)
		}
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func runIssueList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evolve issue list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectRoot := fs.String("project-root", ".", "repository root holding docs/incidents/")
	status := fs.String("status", "", "filter records by status")
	code := fs.String("code", "", "filter records by effectiveness metric code")
	jsonOut := fs.Bool("json", false, "output JSON array")
	if fs.Parse(args) != nil || fs.NArg() > 0 {
		fmt.Fprintln(stderr, issueUsage)
		return 10
	}
	rows, err := incidentkb.List(*projectRoot, *status, *code)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue list: %v\n", err)
		return 1
	}
	if *jsonOut {
		raw, _ := json.MarshalIndent(rows, "", "  ")
		fmt.Fprintf(stdout, "%s\n", raw)
		return 0
	}
	for _, r := range rows {
		fmt.Fprintf(stdout, "%s\t%s\tlegacy=%t\n", r.ID, r.Status, r.Legacy)
	}
	return 0
}

func init() {
	registerVerb(subcommand{Name: "issue", Summary: "Check, render and list incident records: issue evidence|check|render|list", Group: "backlog", Run: runIssue})
}
