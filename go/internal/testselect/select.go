package testselect

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/testselect/modulefile"
)

const goDir = "go/"

type builder struct {
	graph    Graph
	reasons  map[string]map[string]bool
	whole    map[string]bool
	names    map[string][]string
	targets  map[string]bool
	unlisted map[string]bool
}

func Select(in Input) Selection {
	b := &builder{
		graph:    in.Graph,
		reasons:  map[string]map[string]bool{},
		whole:    map[string]bool{},
		names:    map[string][]string{},
		targets:  map[string]bool{},
		unlisted: map[string]bool{},
	}
	changed := changedPaths(in.Changed)
	if slices.ContainsFunc(changed, isModuleFile) {
		return Selection{Whole: true, Cause: CauseModule}
	}
	for _, p := range changed {
		b.fromPath(p)
	}
	b.importers()
	if len(changed) > 0 {
		b.readers(in.Rows, changed)
		b.pack(in.Pack)
	}
	return b.selection()
}

func changedPaths(changes []Change) []string {
	var out []string
	for _, c := range changes {
		for _, p := range []string{c.Path, c.OldPath} {
			if p != "" && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func isModuleFile(p string) bool {
	rel, ok := strings.CutPrefix(p, goDir)
	return ok && modulefile.ChangesEveryPackage(rel)
}

func (b *builder) add(pkg, reason string) {
	if b.reasons[pkg] == nil {
		b.reasons[pkg] = map[string]bool{}
	}
	b.reasons[pkg][reason] = true
	if reason != ReasonReader {
		b.whole[pkg] = true
	}
}

func (b *builder) listed(dir string) bool {
	_, ok := b.graph.Packages[dir]
	return ok
}

func (b *builder) fromPath(p string) {
	rel, ok := strings.CutPrefix(p, goDir)
	if !ok {
		return
	}
	dir := path.Dir(rel)
	if isSource(rel) {
		b.sourceFile(rel, dir)
	} else {
		b.otherFile(dir)
	}
	b.embeds(rel, dir)
}

func isSource(rel string) bool {
	return strings.HasSuffix(rel, ".go") && !slices.Contains(strings.Split(path.Dir(rel), "/"), "testdata")
}

func (b *builder) sourceFile(rel, dir string) {
	if b.listed(dir) {
		b.add(dir, ReasonChanged)
	} else {
		b.unlisted[dir] = true
	}
	if !strings.HasSuffix(rel, "_test.go") {
		b.targets[dir] = true
	}
}

func (b *builder) otherFile(dir string) {
	if dir == "." {
		return
	}
	for d := dir; d != "."; d = path.Dir(d) {
		if b.listed(d) {
			b.add(d, ReasonChanged)
			return
		}
	}
	b.unlisted[dir] = true
}

func (b *builder) embeds(rel, dir string) {
	for d := dir; d != "."; d = path.Dir(d) {
		line, ok := b.graph.Packages[d]
		if !ok {
			continue
		}
		inside := strings.TrimPrefix(rel, d+"/")
		if anyCovers(line.Patterns, inside) {
			b.add(d, ReasonChanged)
			b.targets[d] = true
		}
		if anyCovers(line.TestPatterns, inside) {
			b.add(d, ReasonChanged)
		}
	}
}

func anyCovers(patterns []string, rel string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return covers(pattern, rel) })
}

func covers(pattern, rel string) bool {
	pattern = strings.TrimPrefix(pattern, "all:")
	for d := rel; d != "." && d != "/"; d = path.Dir(d) {
		ok, err := path.Match(pattern, d)
		if ok || err != nil {
			return true
		}
	}
	return false
}

func (b *builder) importers() {
	linked := map[string][]string{}
	for p, deps := range b.graph.TestDeps {
		linked[p] = append(linked[p], deps...)
	}
	for p, line := range b.graph.Packages {
		linked[p] = append(linked[p], line.Deps...)
	}
	for p, deps := range linked {
		if slices.ContainsFunc(deps, func(d string) bool { return d != p && b.targets[d] }) {
			b.add(p, ReasonImporter)
		}
	}
}

func (b *builder) readers(rows []Row, changed []string) {
	for _, row := range rows {
		if !slices.ContainsFunc(changed, func(p string) bool { return rowHolds(row.Path, p) }) {
			continue
		}
		pkg := strings.TrimPrefix(row.Package, "./")
		b.add(pkg, ReasonReader)
		if len(row.Tests) == 0 {
			b.whole[pkg] = true
		}
		b.names[pkg] = append(b.names[pkg], row.Tests...)
	}
}

func rowHolds(rowPath, changed string) bool {
	if rowPath == "/" {
		return true
	}
	dir := strings.TrimSuffix(rowPath, "/")
	return changed == dir || strings.HasPrefix(changed, dir+"/")
}

func (b *builder) pack(patterns []string) {
	for pkg := range b.graph.Packages {
		for _, pattern := range patterns {
			root := strings.TrimSuffix(strings.TrimPrefix(pattern, "./"), "/...")
			if pkg == root || strings.HasPrefix(pkg, root+"/") {
				b.add(pkg, ReasonPack)
			}
		}
	}
}

func (b *builder) selection() Selection {
	sel := Selection{Unlisted: sortedKeys(b.unlisted)}
	for _, pkg := range sortedKeys(b.reasons) {
		entry := Package{Path: pkg}
		for _, reason := range reasonOrder {
			if b.reasons[pkg][reason] {
				entry.Reasons = append(entry.Reasons, reason)
			}
		}
		if !b.whole[pkg] {
			entry.Tests = sortedUnique(b.names[pkg])
		}
		sel.Packages = append(sel.Packages, entry)
	}
	return sel
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedUnique(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return slices.Compact(out)
}
