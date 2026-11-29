//go:build acs

package cycle2709

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	baselineRel       = "go/.cli-lint-baseline.json"
	referenceRel      = "docs/reference/evolve-commands.md"
	registryRel       = "go/cmd/evolve/registry.go"
	summaryLimit      = 80
	lintPackage       = "./internal/cli/clilint"
	staleRule         = "baseline-stale"
	hyphenRule        = "CD-04"
	hyphenVerb        = "loop-stop"
	driftVerbMissing  = "wave"
	driftVerbUnlisted = "ghost-verb"
)

var (
	ownedByThisLane = []string{"CD-30", "CD-31", "CD-35"}

	buildOnce sync.Once
	builtPath string
	buildDir  string
	buildErr  error

	entryStart   = regexp.MustCompile(`\{\s*Name:\s*"([^"]+)"`)
	aliasList    = regexp.MustCompile(`Aliases:\s*\[\]string\{([^}]*)\}`)
	quotedWord   = regexp.MustCompile(`"([^"]+)"`)
	summaryLit   = regexp.MustCompile(`Summary:\s*("(?:[^"\\]|\\.)*")(\s*\+)?`)
	singleDash   = regexp.MustCompile(`(?:^|[\s(\[|,=])-[A-Za-z]{2,}[A-Za-z0-9-]*`)
	buildHistory = regexp.MustCompile(`(?i)phase\s*3|\bv\d+\.\d+|\bports?\b|utilities|helpers`)
)

type registryVerb struct {
	Name, Summary string
	Aliases       []string
	SummaryIsLit  bool
}

type finding struct {
	Rule      string `json:"rule"`
	Verb      string `json:"verb"`
	Fix       string `json:"fix"`
	Baselined bool   `json:"baselined"`
}

type lintReport struct {
	Findings []finding `json:"findings"`
}

type baselineEntry struct {
	Rule string `json:"rule"`
	Verb string `json:"verb"`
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
	dir := filepath.Join(acsassert.RepoRoot(t), "go")
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "cycle2709-evolve-")
		if buildErr != nil {
			return
		}
		builtPath = filepath.Join(buildDir, "evolve")
		_, stderr, _, err := acsassert.SubprocessOutputIn(dir, "go", "build", "-o", builtPath, "./cmd/evolve")
		if err != nil {
			buildErr = err
			t.Logf("go build output tail: %s", acsassert.OutputTail(stderr, 30))
		}
	})
	if buildErr != nil {
		t.Fatalf("cannot build the production binary: %v", buildErr)
	}
	return builtPath
}

func registryVerbs(t *testing.T) []registryVerb {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), registryRel))
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	src := string(raw)
	starts := entryStart.FindAllStringSubmatchIndex(src, -1)
	var out []registryVerb
	for i, loc := range starts {
		end := len(src)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		seg := src[loc[0]:end]
		v := registryVerb{Name: src[loc[2]:loc[3]]}
		if m := aliasList.FindStringSubmatch(seg); m != nil {
			for _, a := range quotedWord.FindAllStringSubmatch(m[1], -1) {
				v.Aliases = append(v.Aliases, a[1])
			}
		}
		if m := summaryLit.FindStringSubmatch(seg); m != nil && m[2] == "" {
			if s, err := strconv.Unquote(m[1]); err == nil {
				v.Summary, v.SummaryIsLit = s, true
			}
		}
		out = append(out, v)
	}
	if len(out) < 100 {
		t.Fatalf("parsed only %d registry verbs from %s", len(out), registryRel)
	}
	return out
}

func helpText(t *testing.T) string {
	t.Helper()
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), evolveBinary(t), "--help")
	if code != 0 {
		t.Fatalf("evolve --help exited %d: %s", code, stderr)
	}
	return stdout
}

type helpVerbLine struct {
	name, summary, group string
}

func parseHelp(help string) (lines []helpVerbLine, groups []string, names map[string]bool) {
	names = map[string]bool{}
	group := ""
	for _, raw := range strings.Split(help, "\n") {
		if raw == "" {
			continue
		}
		if raw[0] != ' ' && raw[0] != '\t' {
			if strings.HasSuffix(raw, ":") && raw != "Usage:" {
				group = strings.TrimSuffix(raw, ":")
				groups = append(groups, raw)
			}
			continue
		}
		fields := strings.Fields(raw)
		name := fields[0]
		summary := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), name))
		lines = append(lines, helpVerbLine{name: name, summary: summary, group: group})
		names[name] = true
	}
	return lines, groups, names
}

func runLint(t *testing.T, root string, args ...string) (lintReport, string, int) {
	t.Helper()
	argv := append([]string{"cli", "lint", "--json", "--project-root", root}, args...)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), evolveBinary(t), argv...)
	var rep lintReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("RED: evolve cli lint --json printed no JSON report (exit %d): %v\nstdout: %s\nstderr: %s", code, err, acsassert.OutputTail(stdout, 10), acsassert.OutputTail(stderr, 10))
	}
	return rep, stdout, code
}

func realReport(t *testing.T) lintReport {
	t.Helper()
	rep, _, code := runLint(t, acsassert.RepoRoot(t))
	if code != 0 {
		t.Fatalf("RED: evolve cli lint exited %d on the tracked tree, want 0", code)
	}
	return rep
}

func baselineOf(findings []finding, drop ...baselineEntry) []baselineEntry {
	var out []baselineEntry
next:
	for _, f := range findings {
		e := baselineEntry{Rule: f.Rule, Verb: f.Verb}
		for _, d := range drop {
			if d == e {
				continue next
			}
		}
		out = append(out, e)
	}
	return out
}

func projectWith(t *testing.T, doc string, baseline []baselineEntry) string {
	t.Helper()
	root := t.TempDir()
	body, err := json.Marshal(map[string]any{"entries": baseline})
	if err != nil {
		t.Fatal(err)
	}
	for rel, content := range map[string]string{referenceRel: doc, baselineRel: string(body)} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func referenceDoc(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), referenceRel))
	if err != nil {
		t.Fatalf("read reference: %v", err)
	}
	return string(raw)
}

func findingFor(rep lintReport, verb string) (finding, bool) {
	for _, f := range rep.Findings {
		if f.Verb == verb && !f.Baselined {
			return f, true
		}
	}
	return finding{}, false
}

func dropLinesMentioning(doc, marker string) string {
	var kept []string
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "#### `"+marker+"`") || strings.HasPrefix(line, "| [`"+marker+"`]") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func TestC2709_001_CLILintPassesOnTheTrackedTreeAgainstItsTrackedBaseline(t *testing.T) {
	rep := realReport(t)
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, baselineRel)) {
		t.Fatalf("RED: %s missing on disk", baselineRel)
	}
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--error-unmatch", baselineRel); code != 0 {
		t.Errorf("RED: %s untracked, it may be gitignored and dropped at ship", baselineRel)
	}
	hyphenSeen := false
	for _, f := range rep.Findings {
		if !f.Baselined {
			t.Errorf("RED: finding %s %s is not in the baseline yet lint exited 0", f.Rule, f.Verb)
		}
		if f.Rule == hyphenRule && f.Verb == hyphenVerb {
			hyphenSeen = true
		}
	}
	if !hyphenSeen {
		t.Errorf("RED: the baseline carries no %s finding for %q, so the registry rules are not linted", hyphenRule, hyphenVerb)
	}
}

func TestC2709_002_NoBaselineEntryRemainsForTheRulesThisLaneFixes(t *testing.T) {
	rep := realReport(t)
	for _, f := range rep.Findings {
		for _, owned := range ownedByThisLane {
			if f.Rule == owned {
				t.Errorf("RED: baseline still carries %s %s; summaries, help coverage and help groups are fixed in this lane", f.Rule, f.Verb)
			}
		}
	}
}

func TestC2709_003_ABreakMissingFromTheBaselineFailsWithRuleVerbAndFix(t *testing.T) {
	rep := realReport(t)
	drop := baselineEntry{Rule: hyphenRule, Verb: hyphenVerb}
	root := projectWith(t, referenceDoc(t), baselineOf(rep.Findings, drop))
	got, stdout, code := runLint(t, root)
	if code != 1 {
		t.Errorf("RED: exit %d with a new break, want 1\n%s", code, acsassert.OutputTail(stdout, 10))
	}
	f, ok := findingFor(got, hyphenVerb)
	if !ok || f.Rule != hyphenRule {
		t.Fatalf("RED: no new %s finding for %q in %+v", hyphenRule, hyphenVerb, got.Findings)
	}
	if strings.TrimSpace(f.Fix) == "" {
		t.Errorf("RED: the finding names no fix: %+v", f)
	}
	for _, other := range got.Findings {
		if other.Verb != hyphenVerb && !other.Baselined {
			t.Errorf("RED: unrelated finding is new: %+v", other)
		}
	}
}

func TestC2709_004_AStaleBaselineEntryFailsSoTheBaselineOnlyShrinks(t *testing.T) {
	rep := realReport(t)
	stale := append(baselineOf(rep.Findings), baselineEntry{Rule: "CD-35", Verb: "no-such-verb"})
	root := projectWith(t, referenceDoc(t), stale)
	got, stdout, code := runLint(t, root)
	if code != 1 {
		t.Errorf("RED: exit %d with a stale baseline entry, want 1\n%s", code, acsassert.OutputTail(stdout, 10))
	}
	f, ok := findingFor(got, "no-such-verb")
	if !ok || f.Rule != staleRule {
		t.Errorf("RED: no %s finding for the stale entry in %+v", staleRule, got.Findings)
	}
}

func TestC2709_005_AVerbMissingFromTheReferenceIsNewDrift(t *testing.T) {
	rep := realReport(t)
	doc := dropLinesMentioning(referenceDoc(t), driftVerbMissing)
	root := projectWith(t, doc, baselineOf(rep.Findings))
	got, stdout, code := runLint(t, root)
	if code != 1 {
		t.Errorf("RED: exit %d with %q missing from the reference, want 1\n%s", code, driftVerbMissing, acsassert.OutputTail(stdout, 10))
	}
	if _, ok := findingFor(got, driftVerbMissing); !ok {
		t.Errorf("RED: no new finding for the verb %q that the reference lost: %+v", driftVerbMissing, got.Findings)
	}
}

func TestC2709_006_AReferenceEntryForAVerbThatDoesNotExistIsNewDrift(t *testing.T) {
	rep := realReport(t)
	doc := referenceDoc(t) + "\n| [`" + driftVerbUnlisted + "`](#" + driftVerbUnlisted + ") | x | RO | yes | conforms |\n\n#### `" + driftVerbUnlisted + "`\n"
	root := projectWith(t, doc, baselineOf(rep.Findings))
	got, stdout, code := runLint(t, root)
	if code != 1 {
		t.Errorf("RED: exit %d with a reference entry for no verb, want 1\n%s", code, acsassert.OutputTail(stdout, 10))
	}
	if _, ok := findingFor(got, driftVerbUnlisted); !ok {
		t.Errorf("RED: no new finding for the unknown reference verb %q: %+v", driftVerbUnlisted, got.Findings)
	}
}

func TestC2709_007_HelpListsEveryActiveNonAliasVerbExactlyOnce(t *testing.T) {
	lines, _, names := parseHelp(helpText(t))
	count := map[string]int{}
	for _, l := range lines {
		count[l.name]++
	}
	for _, v := range registryVerbs(t) {
		if !names[v.Name] {
			t.Errorf("RED: evolve --help does not list the verb %q", v.Name)
		}
		if count[v.Name] > 1 {
			t.Errorf("RED: evolve --help lists %q %d times", v.Name, count[v.Name])
		}
		for _, a := range v.Aliases {
			if names[a] {
				t.Errorf("RED: evolve --help lists the alias %q as a verb", a)
			}
		}
	}
}

func TestC2709_008_EachHelpSummaryIsTheRegistrySummaryAndAtMost80Characters(t *testing.T) {
	lines, _, _ := parseHelp(helpText(t))
	bySummary := map[string]helpVerbLine{}
	for _, l := range lines {
		bySummary[l.name] = l
		if n := utf8.RuneCountInString(l.summary); n > summaryLimit {
			t.Errorf("RED: the help summary of %q has %d characters, limit %d", l.name, n, summaryLimit)
		}
	}
	for _, v := range registryVerbs(t) {
		l, ok := bySummary[v.Name]
		if !ok {
			continue
		}
		if l.summary == "" {
			t.Errorf("RED: the help line of %q has no summary", v.Name)
		}
		if v.SummaryIsLit && l.summary != v.Summary {
			t.Errorf("RED: help summary of %q is %q, the registry says %q", v.Name, l.summary, v.Summary)
		}
		if v.SummaryIsLit && utf8.RuneCountInString(v.Summary) > summaryLimit {
			t.Errorf("RED: the registry summary of %q has %d characters, limit %d", v.Name, utf8.RuneCountInString(v.Summary), summaryLimit)
		}
	}
}

func TestC2709_009_HelpNamesNoSingleDashLongFlag(t *testing.T) {
	for _, line := range strings.Split(helpText(t), "\n") {
		if m := singleDash.FindString(line); m != "" {
			t.Errorf("RED: single-dash flag %q in the help line %q", strings.TrimSpace(m), strings.TrimSpace(line))
		}
	}
}

func TestC2709_010_HelpGroupsTheVerbsByTaskNotByBuildHistory(t *testing.T) {
	lines, groups, _ := parseHelp(helpText(t))
	if len(groups) < 4 {
		t.Errorf("RED: %d help groups %v, want at least 4 task groups", len(groups), groups)
	}
	for _, g := range groups {
		if buildHistory.MatchString(g) {
			t.Errorf("RED: the help group %q is named by build history", g)
		}
	}
	filled := map[string]int{}
	for _, l := range lines {
		if l.group == "" {
			t.Errorf("RED: the verb %q is listed under no group", l.name)
		}
		filled[l.group]++
	}
	for _, g := range groups {
		if filled[strings.TrimSuffix(g, ":")] == 0 {
			t.Errorf("RED: the help group %q holds no verb", g)
		}
	}
}

func TestC2709_011_CLIGroupPrintsItsVerbListAndLintHelpNamesItsFlags(t *testing.T) {
	bin := evolveBinary(t)
	_, stderr, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), bin, "cli")
	if code != 10 {
		t.Errorf("RED: evolve cli with no verb exited %d, want 10", code)
	}
	for _, word := range []string{"lint", "update"} {
		if !strings.Contains(stderr, word) {
			t.Errorf("RED: the usage of evolve cli does not name %q:\n%s", word, acsassert.OutputTail(stderr, 10))
		}
	}
	stdout, errOut, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), bin, "cli", "lint", "--help")
	if code != 0 {
		t.Errorf("RED: evolve cli lint --help exited %d, want 0: %s", code, acsassert.OutputTail(errOut, 5))
	}
	for _, flag := range []string{"--json", "--project-root"} {
		if !strings.Contains(stdout, flag) {
			t.Errorf("RED: evolve cli lint --help does not name %s:\n%s", flag, stdout)
		}
	}
}

func TestC2709_012_CLIUpdateStillRunsAfterTheLintVerbJoinsTheGroup(t *testing.T) {
	_, stderr, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), evolveBinary(t), "cli", "update", "--dry-run", "--project-root", t.TempDir())
	if code != 0 {
		t.Errorf("preservation broken: evolve cli update --dry-run exited %d: %s", code, acsassert.OutputTail(stderr, 8))
	}
}

func TestC2709_013_TheLintPackageTestsPass(t *testing.T) {
	out, stderr, code, _ := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-v", lintPackage)
	out += stderr
	if code != 0 {
		t.Fatalf("RED: go test %s exited %d\n%s", lintPackage, code, acsassert.OutputTail(out, 20))
	}
	if passed := strings.Count(out, "--- PASS:"); passed < 6 {
		t.Errorf("RED: only %d test passes in %s, want at least 6", passed, lintPackage)
	}
	if strings.Contains(out, "--- FAIL:") {
		t.Errorf("RED: a test fails in %s\n%s", lintPackage, acsassert.OutputTail(out, 20))
	}
}

// acs-predicate: config-check
func TestC2709_014_TheNewLintPackageIsEnrolledInTheApicoverGate(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.LineContainsAll(filepath.Join(root, "go", ".apicover-enforce"), lintPackage) {
		t.Errorf("RED: go/.apicover-enforce has no line for %s", lintPackage)
	}
	named := filepath.Join(root, "go", "internal", "cli", "clilint", "apicover_named_test.go")
	if !acsassert.FileExists(t, named) {
		t.Fatalf("RED: %s missing", named)
	}
}
