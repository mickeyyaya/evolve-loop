//go:build acs

package cycle2691

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/prompts"
	"github.com/mickeyyaya/evolve-loop/go/internal/router"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	scoutPersona    = "agents/evolve-scout.md"
	scoutReference  = "agents/evolve-scout-reference.md"
	scoutScan       = "agents/evolve-scout-scan.md"
	dietPlan        = "docs/plans/persona-diet-2026-11.md"
	beforeLoud      = 8
	beforeLines     = 197
	beforeTotalLine = 658
	loudCeiling     = 3
	personaLineMax  = 200
)

var scoutFiles = []string{scoutPersona, scoutReference, scoutScan}

var loudCapitalRE = regexp.MustCompile(`\b(MUST|NEVER|CRITICAL|IMPORTANT|REQUIRED|ALWAYS|MANDATORY|FORBIDDEN|ABSOLUTE|EXACT)\b`)

var gateNames = []string{
	"system-health-complete", "inbox-audit-complete", "backlog-complete",
	"build-plan-written", "research-cache-section", "evals-materialized",
}

func readRepo(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func loudCapitals(text string) int { return len(loudCapitalRE.FindAllString(text, -1)) }

func lineCount(text string) int { return strings.Count(text, "\n") }

func dispatchedPersona(t *testing.T) string {
	t.Helper()
	_, body, err := prompts.ParseFrontmatter(readRepo(t, scoutPersona))
	if err != nil {
		t.Fatalf("frontmatter of %s: %v", scoutPersona, err)
	}
	return prompts.StripOnDemandSections(body)
}

func goTestPasses(t *testing.T, args ...string) {
	t.Helper()
	full := append([]string{"test", "-count=1"}, args...)
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", full...)
	if err != nil || code != 0 {
		t.Fatalf("go %s exit=%d err=%v\n%s\n%s", strings.Join(full, " "), code, err, acsassert.OutputTail(out, 30), acsassert.OutputTail(errOut, 30))
	}
}

type planRow struct {
	cells map[string]string
}

var planColumns = []string{"Persona", "Cycles", "Ship rate", "Retries", "Contract blocks", "Tokens", "Loud capitals", "Lines"}

func scoutPlanRow(t *testing.T, which string) planRow {
	t.Helper()
	prefix := "| `evolve-scout.md` " + which + " |"
	for _, line := range strings.Split(readRepo(t, dietPlan), "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(parts) != len(planColumns) {
			t.Fatalf("plan row %q has %d cells, want %d", line, len(parts), len(planColumns))
		}
		row := planRow{cells: map[string]string{}}
		for i, c := range planColumns {
			row.cells[c] = strings.TrimSpace(parts[i])
		}
		return row
	}
	t.Fatalf("%s has no row starting %q", dietPlan, prefix)
	return planRow{}
}

func (r planRow) number(t *testing.T, column string) int {
	t.Helper()
	n, err := strconv.Atoi(r.cells[column])
	if err != nil {
		t.Fatalf("plan cell %q = %q is not a whole number", column, r.cells[column])
	}
	return n
}

var digitRE = regexp.MustCompile(`\d`)

func TestC2691_001_RouterHeaderPinStillPasses(t *testing.T) {
	goTestPasses(t, "-run", "TestPersonaTemplates_CarryTheHeaderLines", "./internal/router")
}

func TestC2691_002_PromptsPackageStillPasses(t *testing.T) {
	goTestPasses(t, "./internal/prompts")
}

func TestC2691_003_ExplanationPersonaContractStillPasses(t *testing.T) {
	goTestPasses(t, "-run", "TestExplanationPersonaAndSchemaContract_NoDrift", "./internal/explanationdocs")
}

func TestC2691_004_PhaseCoherenceStillPasses(t *testing.T) {
	goTestPasses(t, "./internal/phasecoherence")
}

func TestC2691_005_AcsCycle6StillPasses(t *testing.T) {
	goTestPasses(t, "-tags", "acs", "./acs/cycle6")
}

func TestC2691_006_AcsCycle1101StillPasses(t *testing.T) {
	goTestPasses(t, "-tags", "acs", "./acs/cycle1101")
}

func TestC2691_007_AcsCycle1647StillPasses(t *testing.T) {
	goTestPasses(t, "-tags", "acs", "./acs/cycle1647")
}

func TestC2691_008_AcsCycle2584StillPasses(t *testing.T) {
	goTestPasses(t, "-tags", "acs", "./acs/cycle2584")
}

func TestC2691_009_PlanRecordsBeforeReadingOfTheFourMeasures(t *testing.T) {
	row := scoutPlanRow(t, "before")
	for _, column := range []string{"Cycles", "Ship rate", "Retries", "Contract blocks", "Tokens"} {
		if !digitRE.MatchString(row.cells[column]) {
			t.Errorf("before row of evolve-scout.md has no reading in %q (cell %q): fill it from a command that prints the number", column, row.cells[column])
		}
	}
}

func TestC2691_010_PlanBeforeCountsMatchTheFileAtHead(t *testing.T) {
	row := scoutPlanRow(t, "before")
	if got := row.number(t, "Loud capitals"); got != beforeLoud {
		t.Errorf("before loud capitals = %d, want %d (the count of %s at HEAD)", got, beforeLoud, scoutPersona)
	}
	if got := row.number(t, "Lines"); got != beforeLines {
		t.Errorf("before lines = %d, want %d (the line count of %s at HEAD)", got, beforeLines, scoutPersona)
	}
}

func TestC2691_011_PlanAfterCountsMatchTheRewrittenPersona(t *testing.T) {
	row := scoutPlanRow(t, "after")
	persona := readRepo(t, scoutPersona)
	if got, want := row.number(t, "Loud capitals"), loudCapitals(persona); got != want {
		t.Errorf("after loud capitals = %d, but %s holds %d", got, scoutPersona, want)
	}
	if got, want := row.number(t, "Lines"), lineCount(persona); got != want {
		t.Errorf("after lines = %d, but %s holds %d", got, scoutPersona, want)
	}
}

func TestC2691_012_PlanAfterRowStatesItsReadingStatus(t *testing.T) {
	row := scoutPlanRow(t, "after")
	for _, column := range []string{"Cycles", "Ship rate", "Retries", "Contract blocks", "Tokens"} {
		if row.cells[column] == "" {
			t.Errorf("after row of evolve-scout.md leaves %q empty: write the reading or say it is pending the 10-cycle window", column)
		}
	}
}

func TestC2691_013_ScoutContractSectionsSurvive(t *testing.T) {
	union := readRepo(t, scoutPersona) + "\n" + readRepo(t, scoutReference)
	if !phasecontract.Scout.Complete(union) {
		t.Errorf("the scout producers no longer carry every section of phasecontract.Scout: %v", phasecontract.Scout.Producers)
	}
	for _, s := range phasecontract.Scout.Sections {
		if !s.Present(union) {
			t.Errorf("scout producers lost the contract section %q", s.Canonical)
		}
	}
}

func TestC2691_014_ScoutHeaderLinesAndTokenSurvive(t *testing.T) {
	dispatched := dispatchedPersona(t)
	reference := readRepo(t, scoutReference)
	for _, h := range []string{router.HeaderGoalType, router.HeaderDeliverableKind} {
		if !strings.Contains(dispatched, "`"+h) {
			t.Errorf("dispatched scout persona lost the %q header directive", h)
		}
		if !strings.Contains(reference, "\n"+h) {
			t.Errorf("scout output template lost the %q header line", h)
		}
	}
	for _, needle := range []string{"challenge-token", "scout-report.md", "Deliverable kind", "Selected Tasks"} {
		if !strings.Contains(dispatched, needle) {
			t.Errorf("dispatched scout persona lost %q, a field the scout report readers need", needle)
		}
	}
	if !strings.Contains(reference, "<!-- challenge-token:") {
		t.Errorf("scout output template lost the challenge-token header line")
	}
}

func TestC2691_015_ScoutGateNamesStayInTheDispatchedPersona(t *testing.T) {
	dispatched := dispatchedPersona(t)
	for _, g := range gateNames {
		if !strings.Contains(dispatched, g) {
			t.Errorf("dispatched scout persona (above the Reference Index marker) lost the gate %q", g)
		}
	}
}

func TestC2691_016_ScoutFrontmatterContractSurvives(t *testing.T) {
	fm, _, err := prompts.ParseFrontmatter(readRepo(t, scoutPersona))
	if err != nil {
		t.Fatal(err)
	}
	if fm["name"] != "evolve-scout" {
		t.Errorf("frontmatter name = %v, want evolve-scout", fm["name"])
	}
	if out, _ := fm["output-format"].(string); !strings.Contains(out, "scout-report.md") {
		t.Errorf("frontmatter output-format = %q, want it to name scout-report.md", out)
	}
	if fm["tools"] == nil {
		t.Errorf("frontmatter lost the tools list")
	}
}

func TestC2691_017_NoScoutFileShoutsInCapitals(t *testing.T) {
	for _, f := range scoutFiles {
		if n := loudCapitals(readRepo(t, f)); n > loudCeiling {
			t.Errorf("%s holds %d loud capitals, want at most %d (persona-writing rule 2.1)", f, n, loudCeiling)
		}
	}
}

func TestC2691_018_ScoutPersonaEndsWithAClosingChecklist(t *testing.T) {
	headingRE := regexp.MustCompile(`(?m)^## .+$`)
	headings := headingRE.FindAllString(dispatchedPersona(t), -1)
	if len(headings) == 0 {
		t.Fatal("dispatched scout persona has no ## heading")
	}
	last := headings[len(headings)-1]
	if !regexp.MustCompile(`(?i)^## (closing checklist|before you hand off)`).MatchString(last) {
		t.Errorf("last ## heading of the dispatched scout persona is %q, want a closing checklist (persona-writing part 7)", last)
	}
	body := dispatchedPersona(t)
	tail := body[strings.LastIndex(body, last):]
	if !strings.Contains(tail, "scout-report.md") {
		t.Errorf("the closing checklist does not name the deliverable scout-report.md")
	}
}

func TestC2691_019_ScoutPersonaCarriesTheHeadlessLineOnce(t *testing.T) {
	if n := strings.Count(dispatchedPersona(t), "No one answers questions"); n != 1 {
		t.Errorf("dispatched scout persona carries the headless line %d times, want exactly 1 (persona-writing part 1)", n)
	}
}

func TestC2691_020_ScoutFilesHaveNoReasoningTriggerOrVagueDepthLine(t *testing.T) {
	banned := regexp.MustCompile(`(?i)double-check|think step by step|think carefully|be thorough|"(reasoning|thinking|trace|thoughts)"\s*:|^#+ .*scratchpad`)
	for _, f := range scoutFiles {
		for i, line := range strings.Split(readRepo(t, f), "\n") {
			if m := banned.FindString(line); m != "" {
				t.Errorf("%s:%d holds %q, a reasoning trigger or vague depth line (persona-writing rules 3 and 6)", f, i+1, m)
			}
		}
	}
}

func TestC2691_021_ScoutPersonaFitsTheLineBudgetAndTheSetShrinks(t *testing.T) {
	if n := lineCount(readRepo(t, scoutPersona)); n > personaLineMax {
		t.Errorf("%s has %d lines, want at most %d", scoutPersona, n, personaLineMax)
	}
	total := 0
	for _, f := range scoutFiles {
		total += lineCount(readRepo(t, f))
	}
	if total >= beforeTotalLine {
		t.Errorf("the three scout files hold %d lines, want fewer than %d (the count before the diet)", total, beforeTotalLine)
	}
}

func TestC2691_022_ScoutReferenceHasATableOfContents(t *testing.T) {
	ref := readRepo(t, scoutReference)
	if lineCount(ref) <= 100 {
		return
	}
	head := strings.Join(strings.SplitN(ref, "\n", 40), "\n")
	if !regexp.MustCompile(`(?im)^#+ (table of )?contents`).MatchString(head) {
		t.Errorf("%s has more than 100 lines and no table of contents in its first 40 lines (persona-writing part 7)", scoutReference)
	}
}

func TestC2691_023_ScoutFilesLinkOnlyToFilesThatExist(t *testing.T) {
	root := acsassert.RepoRoot(t)
	linkRE := regexp.MustCompile(`\]\(([^)#\s]+)(?:#[^)]*)?\)`)
	for _, f := range scoutFiles {
		for _, m := range linkRE.FindAllStringSubmatch(readRepo(t, f), -1) {
			target := m[1]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			if !acsassert.PathExists(filepath.Join(root, "agents", target)) && !acsassert.PathExists(filepath.Join(root, target)) {
				t.Errorf("%s links to %q, which resolves from neither agents/ nor the repo root", f, target)
			}
		}
	}
}
