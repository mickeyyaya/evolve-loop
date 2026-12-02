package testselect

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

const testBinarySuffix = ".test"

type listedPackage struct {
	ImportPath         string
	ForTest            string
	Deps               []string
	EmbedPatterns      []string
	TestEmbedPatterns  []string
	XTestEmbedPatterns []string
}

func ParseGraph(r io.Reader, module string) (Graph, error) {
	g := Graph{Packages: map[string]Line{}, TestDeps: map[string][]string{}}
	dec := json.NewDecoder(r)
	for {
		var p listedPackage
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			return g, nil
		}
		if err != nil {
			return Graph{}, fmt.Errorf("testselect: go list output cannot be parsed: %w", err)
		}
		if p.ImportPath == "" {
			return Graph{}, errors.New("testselect: go list output holds a package with no import path")
		}
		g.keep(p, module)
	}
}

func (g Graph) keep(p listedPackage, module string) {
	if p.ForTest != "" || strings.Contains(p.ImportPath, " [") {
		return
	}
	deps := moduleDeps(p.Deps, module)
	if binary, ok := strings.CutSuffix(p.ImportPath, testBinarySuffix); ok {
		if rel, inModule := moduleRel(binary, module); inModule {
			g.TestDeps[rel] = deps
		}
		return
	}
	if rel, inModule := moduleRel(p.ImportPath, module); inModule {
		g.Packages[rel] = Line{
			Deps:         deps,
			Patterns:     p.EmbedPatterns,
			TestPatterns: append(slices.Clone(p.TestEmbedPatterns), p.XTestEmbedPatterns...),
		}
	}
}

func moduleRel(importPath, module string) (string, bool) {
	return strings.CutPrefix(importPath, module+"/")
}

func moduleDeps(deps []string, module string) []string {
	var out []string
	for _, d := range deps {
		bare, _, _ := strings.Cut(d, " [")
		rel, ok := moduleRel(bare, module)
		if ok && !strings.HasSuffix(rel, "_test") {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}
