//go:build acs

package cycle2797

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	referenceRel         = "docs/reference/evolve-commands.md"
	registryRel          = "go/cmd/evolve/registry.go"
	baselineRel          = "go/.cli-lint-baseline.json"
	auditSectionPrefix   = "### 5.2 "
	nextSectionPrefix    = "### "
	auditColumns         = 8
	decisionRetired      = "retired"
	decisionKept         = "kept"
	unknownCommandMarker = "unknown command"
	cmdPackage           = "./cmd/evolve"
	lintPackage          = "./internal/cli/clilint"
	registryAndHelpSuite = `^(TestRegistry_|TestHelpVerbs_|TestRenderHelp_|TestCLILint)`
	maxScannedFileBytes  = 4 << 20
	usageExit            = 2
)

var (
	candidates = strings.Fields(`build-invocation-context consensus-dispatch cycle-simulator detect-nested-claude
		estimate-quota-reset commit-prefix-gate phase-order plan-and-execute phase-watchdog phase-observer fleet
		resolve-llm reachability test-scoped preflight-environment phase-inventory ladder lessons handoff floor
		postmortem land kb issue msg soak-report swarm verdicts tokens stage salvage skill-inventory convergence
		carryover apicover comments`)

	mustRetire = []string{
		"build-invocation-context", "consensus-dispatch", "cycle-simulator", "detect-nested-claude",
		"estimate-quota-reset", "plan-and-execute", "resolve-llm", "phase-order",
	}

	preservedVerbs = strings.Fields(`version help rebuild doctor console-lease setup install uninstall guard ledger
		dossier audit archive dashboard names acs inbox phase agent logs cloud phases serve-phase cycle campaign
		worktree branches continuation checkpoint treewalk gc failures loop loop-stop pr boundary landing wave
		integration ci events auth status ship reset-sha sync-main quality selfheal commit-gate guidance scan
		bridge detect-cli routing cli-routing aggregator fanout-dispatch subagent changelog-gen version-bump
		marketplace-poll release-preflight rollback release prune-ephemeral postedit-validate inbox-mover
		release-consistency release-verify-clis release-verify-binaries release-promote backups skills flags
		signals eval docs solution cycle-health selfcheck compose models clihealth cli practice ratchet test yaml
		cover code context context-fill`)

	treeOrder    = []string{"go", "scripts", ".github", "skills", "agents"}
	scannedTrees = []string{"scripts", ".github", "skills", "agents"}

	refPattern     = regexp.MustCompile(`([A-Za-z0-9_.][A-Za-z0-9_./-]*):(\d+)`)
	verbCellFormat = regexp.MustCompile("^`([a-z0-9-]+)`$")

	buildOnce sync.Once
	builtPath string
	buildDir  string
	buildErr  error

	corpusOnce sync.Once
	corpusHits map[string]map[string][]string
	corpusErr  error
)

type auditRow struct {
	verb     string
	cells    [5]string
	decision string
	reason   string
}

type fileRef struct {
	path string
	line int
}

type lintFinding struct {
	Rule      string `json:"rule"`
	Verb      string `json:"verb"`
	Baselined bool   `json:"baselined"`
}

type lintReport struct {
	Findings []lintFinding `json:"findings"`
}

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	moduleDir := acsassert.GoModuleDir(t)
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "cycle2797-evolve-")
		if buildErr != nil {
			return
		}
		builtPath = filepath.Join(buildDir, "evolve")
		_, stderr, _, err := acsassert.SubprocessOutputIn(moduleDir, "go", "build", "-o", builtPath, cmdPackage)
		if err != nil {
			buildErr = fmt.Errorf("%w: %s", err, acsassert.OutputTail(stderr, 30))
		}
	})
	if buildErr != nil {
		t.Fatalf("cannot build the production binary: %v", buildErr)
	}
	return builtPath
}

func registryNames(t *testing.T, root string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, registryRel), nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", registryRel, err)
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, isIdent := kv.Key.(*ast.Ident)
		lit, isLit := kv.Value.(*ast.BasicLit)
		if !isIdent || !isLit || key.Name != "Name" || lit.Kind != token.STRING {
			return true
		}
		if name, err := strconv.Unquote(lit.Value); err == nil {
			names = append(names, name)
		}
		return true
	})
	if len(names) < 100 {
		t.Fatalf("parsed only %d registry verbs from %s", len(names), registryRel)
	}
	return names
}

func readReference(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, referenceRel))
	if err != nil {
		t.Fatalf("read %s: %v", referenceRel, err)
	}
	return string(raw)
}

func auditSection(reference string) []string {
	var section []string
	inside := false
	for _, line := range strings.Split(reference, "\n") {
		switch {
		case strings.HasPrefix(line, auditSectionPrefix):
			inside = true
		case inside && strings.HasPrefix(line, nextSectionPrefix):
			return section
		}
		if inside {
			section = append(section, line)
		}
	}
	return section
}

func splitCells(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	cells := strings.Split(trimmed, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func readAuditRows(t *testing.T, root string) ([]auditRow, []string) {
	t.Helper()
	var rows []auditRow
	var shape []string
	for _, line := range auditSection(readReference(t, root)) {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		cells := splitCells(line)
		m := verbCellFormat.FindStringSubmatch(cells[0])
		if m == nil {
			continue
		}
		if len(cells) != auditColumns {
			shape = append(shape, fmt.Sprintf("%s: the row has %d cells, the audit table has %d", m[1], len(cells), auditColumns))
			continue
		}
		row := auditRow{verb: m[1], decision: strings.ToLower(strings.Trim(cells[6], "` ")), reason: cells[7]}
		copy(row.cells[:], cells[1:6])
		rows = append(rows, row)
	}
	return rows, shape
}

func parseRefs(cell string) ([]fileRef, bool) {
	if strings.EqualFold(strings.Trim(cell, "` "), "none") {
		return nil, true
	}
	var refs []fileRef
	for _, m := range refPattern.FindAllStringSubmatch(cell, -1) {
		n, _ := strconv.Atoi(m[2])
		refs = append(refs, fileRef{path: m[1], line: n})
	}
	return refs, false
}

func refProblems(root, verb, tree string, ref fileRef) []string {
	where := fmt.Sprintf("%s: %s:%d", verb, ref.path, ref.line)
	switch {
	case !strings.HasPrefix(ref.path, tree+"/"):
		return []string{where + " is cited in the " + tree + "/ column but is outside that tree"}
	case ref.path == registryRel, strings.HasPrefix(ref.path, "docs/"), strings.HasSuffix(ref.path, "_test.go"):
		return []string{where + " is the registry, a document or a test, not a caller"}
	}
	raw, err := os.ReadFile(filepath.Join(root, ref.path))
	if err != nil {
		return []string{where + " names a file that cannot be read"}
	}
	lines := strings.Split(string(raw), "\n")
	if ref.line < 1 || ref.line > len(lines) {
		return []string{where + " names a line outside the file"}
	}
	if !strings.Contains(lines[ref.line-1], verb) {
		return []string{where + " names a line that does not mention the verb"}
	}
	return nil
}

func auditRowProblems(root string, r auditRow) []string {
	var problems []string
	if r.decision != decisionRetired && r.decision != decisionKept {
		problems = append(problems, fmt.Sprintf("%s: the decision %q is neither retired nor kept", r.verb, r.decision))
	}
	if strings.TrimSpace(r.reason) == "" {
		problems = append(problems, r.verb+": the reason cell is empty")
	}
	for i, tree := range treeOrder {
		refs, none := parseRefs(r.cells[i])
		if !none && len(refs) == 0 {
			problems = append(problems, fmt.Sprintf("%s: the %s/ cell is neither none nor a path:line reference", r.verb, tree))
			continue
		}
		for _, ref := range refs {
			problems = append(problems, refProblems(root, r.verb, tree, ref)...)
		}
	}
	return problems
}

func namedCallers(r auditRow) []string {
	var trees []string
	for i, tree := range treeOrder {
		if _, none := parseRefs(r.cells[i]); !none {
			trees = append(trees, tree)
		}
	}
	return trees
}

func decisionProblems(r auditRow, scanned map[string][]string) []string {
	var problems []string
	if r.decision == decisionRetired {
		if trees := namedCallers(r); len(trees) > 0 {
			problems = append(problems, fmt.Sprintf("%s: retired, yet the audit names a caller in %s", r.verb, strings.Join(trees, ", ")))
		}
		for tree, hits := range scanned {
			if len(hits) > 0 {
				problems = append(problems, fmt.Sprintf("%s: retired, yet %s calls it (%s)", r.verb, tree, hits[0]))
			}
		}
	}
	if r.decision == decisionKept && slices.Contains(mustRetire, r.verb) {
		problems = append(problems, r.verb+": kept, yet no tree calls it and its target is gone or replaced")
	}
	return problems
}

func scanProblems(r auditRow, scanned map[string][]string) []string {
	var problems []string
	for i, tree := range treeOrder {
		if tree == "go" {
			continue
		}
		refs, none := parseRefs(r.cells[i])
		hits := scanned[tree]
		switch {
		case none && len(hits) > 0:
			problems = append(problems, fmt.Sprintf("%s: the %s/ cell says none, yet %s invokes the verb", r.verb, tree, hits[0]))
		case !none && len(hits) == 0:
			problems = append(problems, fmt.Sprintf("%s: the %s/ cell names a caller, yet no file of the tree invokes the verb", r.verb, tree))
		}
		for _, ref := range refs {
			if !slices.Contains(hits, fmt.Sprintf("%s:%d", ref.path, ref.line)) {
				problems = append(problems, fmt.Sprintf("%s: %s:%d is not an invocation of the verb", r.verb, ref.path, ref.line))
			}
		}
	}
	return problems
}

func invocations(t *testing.T, root string) map[string]map[string][]string {
	t.Helper()
	corpusOnce.Do(func() {
		patterns := map[string]*regexp.Regexp{}
		corpusHits = map[string]map[string][]string{}
		for _, verb := range candidates {
			patterns[verb] = regexp.MustCompile(`\bevolve\s+` + regexp.QuoteMeta(verb) + `(?:[^A-Za-z0-9_-]|$)`)
			corpusHits[verb] = map[string][]string{}
		}
		for _, tree := range scannedTrees {
			dir := filepath.Join(root, tree)
			if !acsassert.PathExists(dir) {
				continue
			}
			files, err := acsassert.WalkModule(dir, nil)
			if err != nil {
				corpusErr = err
				return
			}
			sort.Strings(files)
			for _, rel := range files {
				raw, err := os.ReadFile(filepath.Join(dir, rel))
				if err != nil || len(raw) > maxScannedFileBytes || bytes.IndexByte(raw, 0) >= 0 {
					continue
				}
				for i, line := range strings.Split(string(raw), "\n") {
					if !strings.Contains(line, "evolve") {
						continue
					}
					for _, verb := range candidates {
						if patterns[verb].MatchString(line) {
							corpusHits[verb][tree] = append(corpusHits[verb][tree], fmt.Sprintf("%s/%s:%d", tree, rel, i+1))
						}
					}
				}
			}
		}
	})
	if corpusErr != nil {
		t.Fatalf("scan the call trees: %v", corpusErr)
	}
	return corpusHits
}

func retiredVerbs(t *testing.T, root string) []string {
	t.Helper()
	set := map[string]bool{}
	for _, verb := range mustRetire {
		set[verb] = true
	}
	rows, _ := readAuditRows(t, root)
	for _, r := range rows {
		if r.decision == decisionRetired && slices.Contains(candidates, r.verb) {
			set[r.verb] = true
		}
	}
	out := make([]string, 0, len(set))
	for verb := range set {
		out = append(out, verb)
	}
	sort.Strings(out)
	return out
}

func keptVerbs(retired []string) []string {
	var kept []string
	for _, verb := range candidates {
		if !slices.Contains(retired, verb) {
			kept = append(kept, verb)
		}
	}
	return kept
}

func requireRows(t *testing.T, root string) []auditRow {
	t.Helper()
	rows, shape := readAuditRows(t, root)
	for _, p := range shape {
		t.Errorf("RED: %s", p)
	}
	if len(rows) == 0 {
		t.Fatalf("RED: %s has no caller audit table in the section that starts with %q", referenceRel, strings.TrimSpace(auditSectionPrefix))
	}
	return rows
}

func TestC2797_001_EveryCandidateHasOneAuditRow(t *testing.T) {
	root := acsassert.RepoRoot(t)
	rows := requireRows(t, root)
	seen := map[string]int{}
	for _, r := range rows {
		seen[r.verb]++
	}
	for _, verb := range candidates {
		switch seen[verb] {
		case 0:
			t.Errorf("RED: the caller audit has no row for the candidate %s", verb)
		case 1:
		default:
			t.Errorf("RED: the caller audit has %d rows for the candidate %s", seen[verb], verb)
		}
	}
	for verb := range seen {
		if !slices.Contains(candidates, verb) {
			t.Errorf("RED: the caller audit has a row for %s, which is no candidate of section 5.2", verb)
		}
	}
}

func TestC2797_002_AuditRowsAreWellFormedAndTheirCitationsAreReal(t *testing.T) {
	root := acsassert.RepoRoot(t)
	for _, r := range requireRows(t, root) {
		for _, problem := range auditRowProblems(root, r) {
			t.Errorf("RED: %s", problem)
		}
	}
}

func TestC2797_003_AuditColumnsOfTheCallTreesMatchAnIndependentScan(t *testing.T) {
	root := acsassert.RepoRoot(t)
	hits := invocations(t, root)
	for _, r := range requireRows(t, root) {
		if !slices.Contains(candidates, r.verb) {
			continue
		}
		for _, problem := range scanProblems(r, hits[r.verb]) {
			t.Errorf("RED: %s", problem)
		}
	}
}

func TestC2797_004_EachDecisionFollowsFromTheAuditedCallers(t *testing.T) {
	root := acsassert.RepoRoot(t)
	hits := invocations(t, root)
	rows := requireRows(t, root)
	decided := map[string]bool{}
	for _, r := range rows {
		decided[r.verb] = true
		for _, problem := range decisionProblems(r, hits[r.verb]) {
			t.Errorf("RED: %s", problem)
		}
	}
	for _, verb := range mustRetire {
		if !decided[verb] {
			t.Errorf("RED: %s has no audit row, so its retirement is not recorded", verb)
		}
	}
}

func TestC2797_005_RetiredVerbsLeaveTheRegistry(t *testing.T) {
	root := acsassert.RepoRoot(t)
	names := registryNames(t, root)
	for _, verb := range retiredVerbs(t, root) {
		if slices.Contains(names, verb) {
			t.Errorf("RED: %s is retired but %s still registers it", verb, registryRel)
		}
	}
}

func TestC2797_006_TheBinaryRejectsEveryRetiredVerbAndHidesItFromHelp(t *testing.T) {
	root := acsassert.RepoRoot(t)
	binary := evolveBinary(t)
	scratch := t.TempDir()
	help, _, helpCode, _ := acsassert.SubprocessOutputIn(scratch, binary, "--help")
	if helpCode != 0 {
		t.Fatalf("evolve --help exited %d", helpCode)
	}
	for _, verb := range retiredVerbs(t, root) {
		for _, args := range [][]string{{verb}, {verb, "--help"}} {
			_, stderr, code, _ := acsassert.SubprocessOutputIn(scratch, binary, args...)
			if code != usageExit || !strings.Contains(stderr, fmt.Sprintf("%s %q", unknownCommandMarker, verb)) {
				t.Errorf("RED: evolve %s exited %d and did not answer unknown command: %s", strings.Join(args, " "), code, acsassert.OutputTail(stderr, 1))
			}
		}
		if regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(verb) + `\s`).MatchString(help) {
			t.Errorf("RED: evolve --help still lists the retired verb %s", verb)
		}
	}
}

func TestC2797_007_RetiredVerbsLeaveTheReferencePageAndTheLintBaseline(t *testing.T) {
	root := acsassert.RepoRoot(t)
	reference := readReference(t, root)
	baseline, err := os.ReadFile(filepath.Join(root, baselineRel))
	if err != nil {
		t.Fatalf("read %s: %v", baselineRel, err)
	}
	for _, verb := range retiredVerbs(t, root) {
		quoted := regexp.QuoteMeta(verb)
		if regexp.MustCompile("(?m)^#### `" + quoted + "`").MatchString(reference) {
			t.Errorf("RED: %s keeps the entry of the retired verb %s", referenceRel, verb)
		}
		if regexp.MustCompile("(?m)^\\| \\[`" + quoted + "`\\]").MatchString(reference) {
			t.Errorf("RED: %s keeps the map row of the retired verb %s", referenceRel, verb)
		}
		if bytes.Contains(baseline, []byte(`"verb": "`+verb+`"`)) {
			t.Errorf("RED: %s keeps a baseline entry of the retired verb %s", baselineRel, verb)
		}
	}
}

func TestC2797_008_KeptCandidatesStayRegisteredAndAnswerHelp(t *testing.T) {
	root := acsassert.RepoRoot(t)
	binary := evolveBinary(t)
	names := registryNames(t, root)
	scratch := t.TempDir()
	for _, verb := range keptVerbs(retiredVerbs(t, root)) {
		if !slices.Contains(names, verb) {
			t.Errorf("a candidate with a caller or no retirement decision left the registry: %s", verb)
			continue
		}
		_, stderr, code, _ := acsassert.SubprocessOutputIn(scratch, binary, verb, "--help")
		if code != 0 || strings.Contains(stderr, unknownCommandMarker) {
			t.Errorf("evolve %s --help exited %d: %s", verb, code, acsassert.OutputTail(stderr, 1))
		}
	}
}

func TestC2797_009_NoVerbOutsideTheCandidateListMovesInTheRegistry(t *testing.T) {
	root := acsassert.RepoRoot(t)
	names := registryNames(t, root)
	for _, verb := range preservedVerbs {
		if !slices.Contains(names, verb) {
			t.Errorf("the registry lost %s, which is no dead-verb candidate", verb)
		}
	}
	for _, name := range names {
		if !slices.Contains(preservedVerbs, name) && !slices.Contains(candidates, name) {
			t.Errorf("the registry gained %s, which is neither a preserved verb nor a candidate", name)
		}
	}
}

func TestC2797_010_CLILintReportsNoNewFindingAndNoneForARetiredVerb(t *testing.T) {
	root := acsassert.RepoRoot(t)
	binary := evolveBinary(t)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), binary, "cli", "lint", "--project-root", root, "--json")
	if code != 0 {
		t.Fatalf("evolve cli lint exited %d: %s%s", code, acsassert.OutputTail(stdout, 8), acsassert.OutputTail(stderr, 8))
	}
	var report lintReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("evolve cli lint --json is not decodable: %v", err)
	}
	retired := retiredVerbs(t, root)
	for _, f := range report.Findings {
		if !f.Baselined {
			t.Errorf("new lint finding %s on %s", f.Rule, f.Verb)
		}
		if slices.Contains(retired, f.Verb) {
			t.Errorf("RED: lint still reports %s on the retired verb %s", f.Rule, f.Verb)
		}
	}
}

func TestC2797_011_RegistryHelpAndLintSuitesPassAfterTheRetirement(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(moduleDir, "go", "test", "-count=1", "-run", registryAndHelpSuite, cmdPackage)
	if code != 0 {
		t.Errorf("the registry, help and lint tests of %s exited %d: %s%s", cmdPackage, code, acsassert.OutputTail(stdout, 25), acsassert.OutputTail(stderr, 10))
	}
	stdout, stderr, code, _ = acsassert.SubprocessOutputIn(moduleDir, "go", "test", "-count=1", lintPackage)
	if code != 0 {
		t.Errorf("the tests of %s exited %d: %s%s", lintPackage, code, acsassert.OutputTail(stdout, 25), acsassert.OutputTail(stderr, 10))
	}
}

func TestC2797_012_AuditCheckersRejectEveryMalformedRowTheyGuardAgainst(t *testing.T) {
	root := acsassert.RepoRoot(t)
	hits := invocations(t, root)
	var issueRef string
	if len(hits["issue"]["skills"]) > 0 {
		issueRef = hits["issue"]["skills"][0]
	}
	if issueRef == "" {
		t.Fatalf("no skill invokes evolve issue, so there is no valid citation to anchor the cases")
	}
	none := [5]string{"none", "none", "none", "none", "none"}
	withSkills := none
	withSkills[3] = "`" + issueRef + "`"
	valid := auditRow{verb: "issue", cells: withSkills, decision: decisionKept, reason: "skills call it"}
	if got := append(auditRowProblems(root, valid), append(scanProblems(valid, hits["issue"]), decisionProblems(valid, hits["issue"])...)...); len(got) != 0 {
		t.Fatalf("the valid control row is refused: %v", got)
	}

	registryCell := none
	registryCell[0] = "go/cmd/evolve/registry.go:55"
	wrongTree := none
	wrongTree[0] = "`" + issueRef + "`"
	missingFile := none
	missingFile[3] = "skills/nope/SKILL.md:1"
	wrongLine := none
	wrongLine[3] = "skills/issue-record/SKILL.md:1"
	notAReference := none
	notAReference[3] = "TBD"

	structural := []struct {
		name string
		row  auditRow
	}{
		{"decision outside the vocabulary", auditRow{verb: "fleet", cells: none, decision: "removed", reason: "x"}},
		{"empty reason", auditRow{verb: "fleet", cells: none, decision: decisionRetired, reason: " "}},
		{"cell that is neither none nor a reference", auditRow{verb: "issue", cells: notAReference, decision: decisionKept, reason: "x"}},
		{"citation of the registry", auditRow{verb: "fleet", cells: registryCell, decision: decisionKept, reason: "x"}},
		{"citation outside its tree", auditRow{verb: "issue", cells: wrongTree, decision: decisionKept, reason: "x"}},
		{"citation of a missing file", auditRow{verb: "issue", cells: missingFile, decision: decisionKept, reason: "x"}},
		{"citation of a line without the verb", auditRow{verb: "fleet", cells: wrongLine, decision: decisionKept, reason: "x"}},
	}
	for _, c := range structural {
		if len(auditRowProblems(root, c.row)) == 0 {
			t.Errorf("auditRowProblems accepted: %s", c.name)
		}
	}

	if len(decisionProblems(auditRow{verb: "issue", cells: withSkills, decision: decisionRetired, reason: "x"}, hits["issue"])) == 0 {
		t.Errorf("decisionProblems accepted a retired verb with a named caller")
	}
	if len(decisionProblems(auditRow{verb: "plan-and-execute", cells: none, decision: decisionKept, reason: "x"}, nil)) == 0 {
		t.Errorf("decisionProblems accepted a kept verb with no caller whose target is gone")
	}
	if len(scanProblems(auditRow{verb: "issue", cells: none, decision: decisionKept, reason: "x"}, hits["issue"])) == 0 {
		t.Errorf("scanProblems accepted none for a verb that skills invoke")
	}
	if len(scanProblems(auditRow{verb: "fleet", cells: withSkills, decision: decisionKept, reason: "x"}, hits["fleet"])) == 0 {
		t.Errorf("scanProblems accepted a skills caller for a verb that no skill invokes")
	}
}
