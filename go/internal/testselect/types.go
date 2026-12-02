// Package testselect selects the packages whose tests a change can turn red, with the reason for each.
// See docs/architecture/packages/internal-testselect.md.
package testselect

const (
	ReasonChanged  = "changed"
	ReasonImporter = "importer"
	ReasonReader   = "reader"
	ReasonPack     = "pack"

	CauseModule = "module"
	CauseGraph  = "graph"
	CauseDiff   = "diff"
	CauseBase   = "base"
)

var reasonOrder = []string{ReasonChanged, ReasonImporter, ReasonReader, ReasonPack}

type Change struct {
	Path    string
	OldPath string
}

type Row struct {
	Package string
	Path    string
	Tests   []string
}

type Line struct {
	Deps         []string
	Patterns     []string
	TestPatterns []string
}

type Graph struct {
	Packages map[string]Line
	TestDeps map[string][]string
}

type Input struct {
	Changed []Change
	Graph   Graph
	Rows    []Row
	Pack    []string
}

type Package struct {
	Path    string   `json:"path"`
	Reasons []string `json:"reasons"`
	Tests   []string `json:"tests,omitempty"`
}

type Selection struct {
	Whole    bool
	Cause    string
	Packages []Package
	Unlisted []string
}
