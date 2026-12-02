package testselect

import (
	"slices"
	"sort"
	"strings"
)

type Key struct {
	Package string
	Test    string
}

type Reds struct {
	Packages []string
	Keys     []Key
	Unnamed  bool
}

type Escape struct {
	Package string   `json:"package"`
	Tests   []string `json:"tests,omitempty"`
}

func Escapes(sel Selection, module string, reds Reds) ([]Escape, bool) {
	unnamed := reds.Unnamed || (len(reds.Keys) == 0 && len(reds.Packages) == 0)
	if sel.Whole {
		return nil, unnamed
	}
	held := map[string]Package{}
	for _, p := range sel.Packages {
		held[p.Path] = p
	}
	found := map[string][]string{}
	for _, pkg := range reds.Packages {
		rel := relTo(module, pkg)
		if _, seen := found[rel]; !seen && !isHeld(held, rel) {
			found[rel] = nil
		}
	}
	for _, key := range reds.Keys {
		rel := relTo(module, key.Package)
		if p, ok := held[rel]; !ok || (len(p.Tests) > 0 && !slices.Contains(p.Tests, key.Test)) {
			found[rel] = append(found[rel], key.Test)
		}
	}
	return escapeList(found), unnamed
}

func isHeld(held map[string]Package, rel string) bool {
	_, ok := held[rel]
	return ok
}

func relTo(module, importPath string) string {
	rel, ok := strings.CutPrefix(importPath, module+"/")
	if !ok {
		return importPath
	}
	return rel
}

func escapeList(found map[string][]string) []Escape {
	var out []Escape
	for _, pkg := range sortedKeys(found) {
		out = append(out, Escape{Package: pkg, Tests: sortedUnique(found[pkg])})
	}
	return out
}

func ClosureGap(sel Selection, enforced func([]string) []string) []string {
	var entries []string
	for _, p := range sel.Packages {
		if slices.Contains(p.Reasons, ReasonImporter) {
			entries = append(entries, "./"+p.Path)
		}
	}
	kept := enforced(entries)
	var gap []string
	for _, entry := range entries {
		if !slices.Contains(kept, entry) {
			gap = append(gap, strings.TrimPrefix(entry, "./"))
		}
	}
	sort.Strings(gap)
	return gap
}

func Counts(sel Selection) map[string]int {
	counts := map[string]int{}
	for _, reason := range reasonOrder {
		counts[reason] = 0
	}
	for _, p := range sel.Packages {
		for _, reason := range p.Reasons {
			counts[reason]++
		}
	}
	return counts
}
