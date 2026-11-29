// Package docrefs proves that each path:line cite, relative link and anchor in a doc of record,
// a plan or a research note points at something that exists.
// See docs/architecture/packages/internal-docrefs.md.
package docrefs

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/mickeyyaya/evolve-loop/go/internal/docmd"
)

const BaselineRelPath = "internal/docrefs/baseline.json"

const (
	KindFileMissing    = "file-missing"
	KindLinePastEnd    = "line-past-end"
	KindLinkMissing    = "link-missing"
	KindAnchorMissing  = "anchor-missing"
	KindRegionUnclosed = "region-unclosed"
	KindCiteOutside    = "cite-outside"
)

type Miss struct {
	Doc    string
	Line   int
	Kind   string
	Cite   string
	Reason string
}

var scopes = append(slices.Clone(docmd.Record), docmd.Scope{Dir: "docs/plans", Recursive: true}, docmd.Scope{Dir: "docs/research", Recursive: true})

func InScope(rel string) bool { return docmd.Contains(scopes, rel) }

func Docs(root string) ([]string, error) {
	docs, err := docmd.Walk(root, scopes)
	if err != nil {
		return nil, fmt.Errorf("docrefs: walk: %w", err)
	}
	return docs, nil
}

func Misses(root string) ([]Miss, error) {
	docs, err := Docs(root)
	if err != nil {
		return nil, err
	}
	return Collect(root, docs)
}

func Collect(root string, docs []string) ([]Miss, error) {
	r := newResolver(root)
	var out []Miss
	for _, doc := range docs {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(doc)))
		if err != nil {
			return nil, fmt.Errorf("docrefs: %w", err)
		}
		for _, s := range sitesIn(doc, string(body)) {
			miss, found, err := r.judge(s)
			if err != nil {
				return nil, fmt.Errorf("docrefs: %w", err)
			}
			if found {
				out = append(out, miss)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return lessMiss(out[i], out[j]) })
	return out, nil
}

func lessMiss(a, b Miss) bool {
	if a.Doc != b.Doc {
		return a.Doc < b.Doc
	}
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Cite < b.Cite
}

func rowOf(m Miss) docmd.Row { return docmd.Row{Doc: m.Doc, Key: m.Cite} }

type StaleRow struct {
	Doc  string
	Cite string
}

type Verdict struct {
	Outside   []Miss
	Stale     []StaleRow
	Baselined int
}

func verdictOf(core docmd.Verdict[Miss]) Verdict {
	v := Verdict{Outside: core.Outside, Baselined: core.Baselined}
	for _, row := range core.Stale {
		v.Stale = append(v.Stale, StaleRow{Doc: row.Doc, Cite: row.Key})
	}
	return v
}

func (v Verdict) core() docmd.Verdict[Miss] {
	core := docmd.Verdict[Miss]{Outside: v.Outside, Baselined: v.Baselined}
	for _, row := range v.Stale {
		core.Stale = append(core.Stale, docmd.Row{Doc: row.Doc, Key: row.Cite})
	}
	return core
}

func Judge(misses []Miss, baseline map[string][]string) Verdict {
	return verdictOf(docmd.Judge(misses, rowOf, docmd.Baseline(baseline)))
}

func (v Verdict) Within(docs []string) Verdict { return verdictOf(v.core().Within(docs)) }

func (v Verdict) Problems() []string {
	problems := v.core().StaleProblems(BaselineRelPath)
	for _, m := range v.Outside {
		problems = append(problems, fmt.Sprintf("%s:%d %s %s: %s; fix the cite, never add a baseline row", m.Doc, m.Line, m.Kind, m.Cite, m.Reason))
	}
	sort.Strings(problems)
	return problems
}

func Check(misses []Miss, baseline map[string][]string) []string {
	return Judge(misses, baseline).Problems()
}

func LoadBaseline(root string) (map[string][]string, error) {
	body, err := os.ReadFile(filepath.Join(root, "go", filepath.FromSlash(BaselineRelPath)))
	if err != nil {
		return nil, fmt.Errorf("docrefs: read baseline: %w", err)
	}
	baseline, err := docmd.ParseBaseline(body, BaselineRelPath)
	return baseline, err
}

func Scan(root string) ([]string, error) {
	misses, err := Misses(root)
	if err != nil {
		return nil, err
	}
	baseline, err := LoadBaseline(root)
	if err != nil {
		return nil, err
	}
	return Check(misses, baseline), nil
}
