// Package admission decides which todos can run at once by their package cells, with one hub cell of capacity one.
// See docs/architecture/packages/internal-admission.md.
package admission

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
)

const HubCell = "hub"

const FamilyCellPrefix = "family:"

const (
	PhaseBuild = "build"
	PhaseShip  = "ship"
)

type Graph interface {
	Packages(files []string) []string
	Deps(pkg string) []string
	Hubs() map[string]bool
}

type leafGraph interface {
	IsLeaf(pkg string) bool
}

type Holding struct {
	Lane      string
	Todo      fleet.Todo
	Phase     string
	FinalDiff []string
}

type Release struct {
	Holder string
	Cells  []string
	Todo   string
}

type Decision struct {
	ID         string
	Rank       int
	Cells      []string
	BlockedBy  string
	FamilyHold bool
}

type ShadowAdmission struct {
	ID     string
	Rank   int
	Cells  []string
	HeldBy string
	Reason string
}

type Admitter struct {
	Graph        Graph
	Text         func(id string) string
	Optimistic   bool
	FileCells    []string
	OnShadow     func(ShadowAdmission)
	OnOptimistic func(ShadowAdmission)
	OnFileGrain  func(ShadowAdmission)
	OnWait       func(Decision)
	OnRelease    func(Release)
}

type footprint struct {
	edits  map[string]bool
	files  map[string]bool
	filePk map[string]bool
	paths  map[string]bool
	reach  map[string]bool
	hub    bool
	family string
}

type holder struct {
	lane      string
	fp        footprint
	ship      bool
	shipFiles map[string]bool
	fullFP    footprint
}

var namedPackagePath = regexp.MustCompile(`go/internal/[A-Za-z0-9_./-]+`)

func (a Admitter) Admit(inFlight []Holding, candidates []fleet.Todo, scanK int) (admitted, waiting []Decision) {
	holders := make([]holder, 0, len(inFlight)+len(candidates))
	for _, h := range inFlight {
		holders = append(holders, a.newHolder(h))
	}
	for rank, td := range candidates {
		if len(admitted) == scanK {
			break
		}
		fp := a.footprintOf(td)
		d := Decision{ID: td.ID, Rank: rank, Cells: fp.cells()}
		if blocker, busy := a.firstConflict(holders, td, fp); busy {
			d.BlockedBy = blocker.lane
			if !blocker.ship {
				d.FamilyHold = sameFamily(blocker.fp, fp) && !a.heldWithoutFamily(holders, td, fp)
				a.recordShadow(holders, fp, d, blocker)
			}
			a.recordWait(d)
			waiting = append(waiting, d)
			continue
		}
		if !a.recordOptimistic(holders, fp, d) {
			a.recordFileGrain(holders, fp, d)
		}
		a.recordRelease(holders, fp, td.ID)
		holders = append(holders, holder{lane: td.ID, fp: fp})
		admitted = append(admitted, d)
	}
	return admitted, waiting
}

func (a Admitter) newHolder(h Holding) holder {
	fp := a.footprintOf(h.Todo)
	if h.Phase != PhaseShip {
		return holder{lane: h.Lane, fp: fp}
	}
	shipFiles := shipFileSet(h.FinalDiff)
	if len(shipFiles) == 0 {
		return holder{lane: h.Lane, fp: fp}
	}
	return holder{lane: h.Lane, ship: true, shipFiles: shipFiles, fullFP: fp}
}

func shipFileSet(files []string) map[string]bool {
	out := make(map[string]bool, len(files))
	for _, f := range files {
		if strings.TrimSpace(f) != "" {
			out[filepath.ToSlash(filepath.Clean(f))] = true
		}
	}
	return out
}

func (a Admitter) firstConflict(holders []holder, td fleet.Todo, fp footprint) (holder, bool) {
	for _, h := range holders {
		if h.conflictsWith(a, td, fp) {
			return h, true
		}
	}
	return holder{}, false
}

func (a Admitter) blocks(x, y footprint) bool {
	if a.Optimistic {
		return sharedEdit(x, y)
	}
	return conflict(x, y)
}

func (h holder) conflictsWith(a Admitter, td fleet.Todo, fp footprint) bool {
	if h.ship {
		return h.conflictsShip(a, td, fp)
	}
	return a.blocks(h.fp, fp)
}

func (h holder) conflictsShip(a Admitter, td fleet.Todo, fp footprint) bool {
	files := fileList(td)
	if len(files) == 0 {
		for pkg := range fp.edits {
			for sf := range h.shipFiles {
				if slices.Contains(a.Graph.Packages([]string{sf}), pkg) {
					return true
				}
			}
		}
		return false
	}
	for _, f := range files {
		clean := filepath.ToSlash(filepath.Clean(f))
		if h.shipFiles[clean] {
			return true
		}
		dir := strings.TrimSuffix(clean, "/") + "/"
		for sf := range h.shipFiles {
			if strings.HasPrefix(sf, dir) {
				return true
			}
		}
	}
	return false
}

func (a Admitter) recordRelease(holders []holder, fp footprint, todo string) {
	if a.OnRelease == nil {
		return
	}
	for _, h := range holders {
		if h.ship && a.blocks(h.fullFP, fp) {
			a.OnRelease(Release{Holder: h.lane, Cells: freedCells(h.fullFP, h.shipFiles), Todo: todo})
		}
	}
}

func freedCells(fullFP footprint, kept map[string]bool) []string {
	var freed []string
	for _, c := range fullFP.cells() {
		if !kept[c] && !kept["go/"+c] {
			freed = append(freed, c)
		}
	}
	return freed
}

func (a Admitter) recordShadow(holders []holder, fp footprint, d Decision, blocker holder) {
	if a.OnShadow == nil || a.Optimistic {
		return
	}
	for _, h := range holders {
		if sharedEdit(h.fp, fp) {
			return
		}
	}
	a.OnShadow(ShadowAdmission{ID: d.ID, Rank: d.Rank, Cells: d.Cells, HeldBy: d.BlockedBy, Reason: "reach meets " + reachMet(blocker.fp, fp)})
}

func (a Admitter) recordWait(d Decision) {
	if a.OnWait != nil {
		a.OnWait(d)
	}
}

func (a Admitter) recordOptimistic(holders []holder, fp footprint, d Decision) bool {
	if a.OnOptimistic == nil {
		return false
	}
	for _, h := range holders {
		if conflict(h.fp, fp) {
			a.OnOptimistic(ShadowAdmission{ID: d.ID, Rank: d.Rank, Cells: d.Cells, HeldBy: h.lane, Reason: "reach meets " + reachMet(h.fp, fp)})
			return true
		}
	}
	return false
}

func (a Admitter) recordFileGrain(holders []holder, fp footprint, d Decision) {
	if a.OnFileGrain == nil {
		return
	}
	for _, h := range holders {
		if pkg := sharedFilePackage(h.fp, fp); pkg != "" {
			a.OnFileGrain(ShadowAdmission{ID: d.ID, Rank: d.Rank, Cells: d.Cells, HeldBy: h.lane, Reason: "file grain in " + pkg})
			return
		}
	}
}

func sharedFilePackage(x, y footprint) string {
	var met []string
	for p := range x.filePk {
		if y.filePk[p] {
			met = append(met, strings.TrimPrefix(p, ModulePath+"/"))
		}
	}
	if len(met) == 0 {
		return ""
	}
	return slices.Min(met)
}

func reachMet(x, y footprint) string {
	var met []string
	for _, pair := range [][2]map[string]bool{{x.edits, y.reach}, {y.edits, x.reach}} {
		for p := range pair[0] {
			if pair[1][p] {
				met = append(met, strings.TrimPrefix(p, ModulePath+"/"))
			}
		}
	}
	return slices.Min(met)
}

func conflict(x, y footprint) bool {
	return sharedEdit(x, y) || meets(x.edits, y.reach) || meets(y.edits, x.reach)
}

func sharedEdit(x, y footprint) bool {
	return (x.hub && y.hub) || meets(x.edits, y.edits) || meets(x.files, y.files) || meets(x.paths, y.paths) || meets(x.edits, y.filePk) || meets(y.edits, x.filePk) || sameFamily(x, y)
}

func (a Admitter) heldWithoutFamily(holders []holder, td fleet.Todo, fp footprint) bool {
	fp.family = ""
	for _, h := range holders {
		if h.ship {
			if h.conflictsShip(a, td, fp) {
				return true
			}
			continue
		}
		h.fp.family = ""
		if a.blocks(h.fp, fp) {
			return true
		}
	}
	return false
}

func sameFamily(x, y footprint) bool {
	return x.family != "" && x.family == y.family
}

func meets(x, y map[string]bool) bool {
	for k := range x {
		if y[k] {
			return true
		}
	}
	return false
}

func (a Admitter) footprintOf(td fleet.Todo) footprint {
	whole, fileKeys, hub := a.edited(td)
	hubs := a.Graph.Hubs()
	fp := footprint{edits: map[string]bool{}, files: map[string]bool{}, filePk: map[string]bool{}, paths: a.looseFiles(td), reach: map[string]bool{}, hub: hub, family: idFamily(td.ID)}
	for _, p := range whole {
		fp.edits[p] = true
		fp.hub = fp.hub || hubs[p]
	}
	for key, p := range fileKeys {
		if fp.edits[p] {
			continue
		}
		fp.files[key] = true
		fp.filePk[p] = true
		fp.hub = fp.hub || hubs[p]
	}
	for _, p := range a.reachRoots(td, whole) {
		for _, d := range a.Graph.Deps(p) {
			if !hubs[d] {
				fp.reach[d] = true
			}
		}
	}
	return fp
}

func (a Admitter) reachRoots(td fleet.Todo, pkgs []string) []string {
	code := a.codePackages(td)
	lg, leafAware := a.Graph.(leafGraph)
	var roots []string
	for _, p := range pkgs {
		if (leafAware && lg.IsLeaf(p)) || (code != nil && !code[p]) {
			continue
		}
		roots = append(roots, p)
	}
	return roots
}

func (a Admitter) codePackages(td fleet.Todo) map[string]bool {
	files := fileList(td)
	if len(files) == 0 {
		return nil
	}
	code := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for _, p := range a.Graph.Packages([]string{f}) {
			code[p] = true
		}
	}
	return code
}

func (a Admitter) edited(td fleet.Todo) (whole []string, fileKeys map[string]string, hub bool) {
	files := fileList(td)
	if len(files) == 0 {
		whole = a.Graph.Packages(namedPaths(a.text(td.ID)))
		return whole, nil, len(whole) == 0
	}
	fileKeys = map[string]string{}
	var rest []string
	for _, f := range files {
		if pkg, ok := a.fileCell(f); ok {
			fileKeys[pkg+"/"+path.Base(filepath.ToSlash(f))] = pkg
			continue
		}
		rest = append(rest, f)
	}
	return a.Graph.Packages(rest), fileKeys, slices.ContainsFunc(files, globalZone)
}

func (a Admitter) looseFiles(td fleet.Todo) map[string]bool {
	paths := map[string]bool{}
	for _, f := range fileList(td) {
		if len(a.Graph.Packages([]string{f})) == 0 && !globalZone(f) {
			paths[filepath.ToSlash(filepath.Clean(f))] = true
		}
	}
	return paths
}

func (a Admitter) fileCell(file string) (string, bool) {
	lg, leafAware := a.Graph.(leafGraph)
	if !leafAware || len(a.FileCells) == 0 || !strings.HasSuffix(file, ".go") {
		return "", false
	}
	pkgs := a.Graph.Packages([]string{file})
	if len(pkgs) != 1 || !lg.IsLeaf(pkgs[0]) || !slices.Contains(a.FileCells, strings.TrimPrefix(pkgs[0], ModulePath+"/")) {
		return "", false
	}
	return pkgs[0], true
}

func fileList(td fleet.Todo) []string {
	if len(td.Files) == 1 && td.Files[0] == td.ID {
		return nil
	}
	return td.Files
}

func namedPaths(text string) []string {
	found := namedPackagePath.FindAllString(text, -1)
	for i, p := range found {
		found[i] = strings.TrimRight(p, "./")
	}
	return found
}

func (a Admitter) text(id string) string {
	if a.Text == nil {
		return ""
	}
	return a.Text(id)
}

const moduleMakefile = "go/Makefile"

func globalZone(file string) bool {
	return fleet.IsGlobalZone(file) || fleet.IsGlobalZone(strings.TrimPrefix(file, "go/")) || filepath.Clean(file) == moduleMakefile
}

var mintedWithACycle = regexp.MustCompile(`^(retro|cycle)-[0-9]+-`)

func idFamily(id string) string {
	family, _, found := strings.Cut(id, "-")
	if !found || family == "" || kernelMinted(id) {
		return ""
	}
	return FamilyCellPrefix + family
}

func kernelMinted(id string) bool {
	return strings.HasPrefix(id, "practice-") || strings.HasPrefix(id, "auto-retro-") || strings.HasPrefix(id, "auto-heuristic-demotion-") || strings.Contains(id, "/") || mintedWithACycle.MatchString(id)
}

func (fp footprint) cells() []string {
	out := make([]string, 0, len(fp.edits)+len(fp.files)+len(fp.paths)+2)
	for _, keys := range []map[string]bool{fp.edits, fp.files, fp.paths} {
		for k := range keys {
			out = append(out, strings.TrimPrefix(k, ModulePath+"/"))
		}
	}
	if fp.family != "" {
		out = append(out, fp.family)
	}
	slices.Sort(out)
	if fp.hub {
		out = append([]string{HubCell}, out...)
	}
	return out
}
