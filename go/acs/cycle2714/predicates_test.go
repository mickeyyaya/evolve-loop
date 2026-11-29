//go:build acs

package cycle2714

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

var reportSections = []string{
	"## Handoff Summary", "## Discovery Summary", "## Key Findings", "## Research",
	"## Research → Implementation Map", "## Hypotheses", "## Beyond-the-Ask Hypotheses",
	"## Selected Tasks", "## Acceptance Criteria Summary", "## Carryover Decisions",
	"## Deferred", "## Decision Trace", "## Build Plan Summary", "## Research Cache", "## Reflection",
}

var planColumns = []string{"Persona", "Cycles", "Ship rate", "Retries", "Contract blocks", "Tokens", "Loud capitals", "Lines"}

var measureColumns = []string{"Cycles", "Ship rate", "Retries", "Contract blocks", "Tokens"}

var digitRE = regexp.MustCompile(`\d`)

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

func scoutUnion(t *testing.T) string {
	t.Helper()
	return readRepo(t, scoutPersona) + "\n" + readRepo(t, scoutReference)
}

func goTest(t *testing.T, args ...string) string {
	t.Helper()
	full := append([]string{"test", "-count=1"}, args...)
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", full...)
	if err != nil || code != 0 {
		t.Fatalf("go %s exit=%d err=%v\n%s\n%s", strings.Join(full, " "), code, err, acsassert.OutputTail(out, 30), acsassert.OutputTail(errOut, 30))
	}
	return out
}

func acsPinsPass(t *testing.T, pkg string, names ...string) {
	t.Helper()
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out := goTest(t, "-tags", "acs", "-v", "-run", pattern, "./acs/"+pkg)
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s: pin test %s did not run and pass (deleted, renamed or skipped?)\n%s", pkg, name, acsassert.OutputTail(out, 20))
		}
	}
}

type planRow map[string]string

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
		row := planRow{}
		for i, c := range planColumns {
			row[c] = strings.TrimSpace(parts[i])
		}
		return row
	}
	t.Fatalf("%s has no row starting %q", dietPlan, prefix)
	return nil
}

func (r planRow) number(t *testing.T, column string) int {
	t.Helper()
	n, err := strconv.Atoi(r[column])
	if err != nil {
		t.Fatalf("plan cell %q = %q is not a whole number", column, r[column])
	}
	return n
}

func TestC2714_001_RouterHeaderPinStillPasses(t *testing.T) {
	goTest(t, "-run", "TestPersonaTemplates_CarryTheHeaderLines", "./internal/router")
}

func TestC2714_002_PromptsPackageStillPasses(t *testing.T) {
	goTest(t, "./internal/prompts")
}

func TestC2714_003_ExplanationPersonaContractStillPasses(t *testing.T) {
	goTest(t, "-run", "TestExplanationPersonaAndSchemaContract_NoDrift", "./internal/explanationdocs")
}

func TestC2714_004_PhaseCoherenceStillPasses(t *testing.T) {
	goTest(t, "./internal/phasecoherence")
}

func TestC2714_005_AcsCycle6ScoutPinsStillPass(t *testing.T) {
	acsPinsPass(t, "cycle6",
		"TestC6_009_ScoutMdHasKBRecallStep",
		"TestC6_011_ScoutMdRetainsFiveSectionHeaders")
}

func TestC2714_006_AcsCycle412ScoutPinsStillPass(t *testing.T) {
	acsPinsPass(t, "cycle412",
		"TestC412_001_NoLegacyScriptRefsInAnyPrompt",
		"TestC412_003_GateAnchorsPreserved",
		"TestC412_004_NoFileGutted",
		"TestC412_005_NoV12StatusDisclaimers",
		"TestC412_007_AllScoutReferenceSectionsPresent",
		"TestC412_008_ReferencePointerNotAmputated")
}

func TestC2714_007_AcsCycle419ScoutPinsStillPass(t *testing.T) {
	acsPinsPass(t, "cycle419",
		"TestC419_001_ScoutLineCountAtFloor",
		"TestC419_002_ScoutByteCountAtFloor",
		"TestC419_003_ScoutFrontmatterPreserved",
		"TestC419_004_ScoutOutputSectionsPreserved",
		"TestC419_005_ScoutGatesAndTokenPreserved",
		"TestC419_006_ScoutAntiGamingFloor_Negative",
		"TestC419_007_ScoutNoDuplicateHeadings",
		"TestC419_008_ScoutPromptsAndPhaseSuiteGreen",
		"TestAmp419_S09_ScoutEvalMaterializationGatePhrase",
		"TestAmp419_S10_ScoutChallengeTokenMandatoryContext")
}

func TestC2714_008_PlanRecordsBeforeReadingOfTheFourMeasures(t *testing.T) {
	row := scoutPlanRow(t, "before")
	for _, column := range measureColumns {
		if !digitRE.MatchString(row[column]) {
			t.Errorf("before row of evolve-scout.md has no reading in %q (cell %q)", column, row[column])
		}
	}
}

func TestC2714_009_PlanBeforeCountsMatchTheBaselinePersona(t *testing.T) {
	row := scoutPlanRow(t, "before")
	if got := row.number(t, "Loud capitals"); got != beforeLoud {
		t.Errorf("before loud capitals = %d, want %d", got, beforeLoud)
	}
	if got := row.number(t, "Lines"); got != beforeLines {
		t.Errorf("before lines = %d, want %d", got, beforeLines)
	}
}

func TestC2714_010_PlanAfterCountsMatchTheRewrittenPersona(t *testing.T) {
	row := scoutPlanRow(t, "after")
	persona := readRepo(t, scoutPersona)
	if got, want := row.number(t, "Loud capitals"), loudCapitals(persona); got != want {
		t.Errorf("after loud capitals = %d, but %s holds %d", got, scoutPersona, want)
	}
	if got, want := row.number(t, "Lines"), lineCount(persona); got != want {
		t.Errorf("after lines = %d, but %s holds %d", got, scoutPersona, want)
	}
}

func TestC2714_011_PlanAfterRowStatesItsReadingStatus(t *testing.T) {
	row := scoutPlanRow(t, "after")
	for _, column := range measureColumns {
		if row[column] == "" {
			t.Errorf("after row of evolve-scout.md leaves %q empty", column)
		}
	}
}

func TestC2714_012_ScoutContractSectionsSurvive(t *testing.T) {
	union := scoutUnion(t)
	if !phasecontract.Scout.Complete(union) {
		t.Errorf("the scout producers no longer carry every section of phasecontract.Scout: %v", phasecontract.Scout.Producers)
	}
	for _, s := range phasecontract.Scout.Sections {
		if !s.Present(union) {
			t.Errorf("scout producers lost the contract section %q", s.Canonical)
		}
	}
}

func TestC2714_013_ScoutReportSectionListSurvives(t *testing.T) {
	union := scoutUnion(t)
	for _, section := range reportSections {
		if !strings.Contains(union, section) {
			t.Errorf("scout persona and reference lost the report section %q", section)
		}
	}
}

func TestC2714_014_ScoutHeaderLinesAndTokenSurvive(t *testing.T) {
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

func TestC2714_015_ScoutGateNamesStayInTheDispatchedPersona(t *testing.T) {
	dispatched := dispatchedPersona(t)
	for _, g := range gateNames {
		if !strings.Contains(dispatched, g) {
			t.Errorf("dispatched scout persona lost the gate %q", g)
		}
	}
}

func TestC2714_016_ScoutFrontmatterContractSurvives(t *testing.T) {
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

func TestC2714_017_ContractCheckRejectsAPersonaWithoutSelectedTasks(t *testing.T) {
	union := scoutUnion(t)
	stripped := strings.NewReplacer("## Selected Tasks", "## Chosen", "## Proposed Tasks", "## Chosen").Replace(union)
	if phasecontract.Scout.Complete(stripped) {
		t.Errorf("phasecontract.Scout.Complete accepts text with no Selected Tasks section: the contract predicates are vacuous")
	}
}

func TestC2714_018_NoScoutFileShoutsInCapitals(t *testing.T) {
	for _, f := range scoutFiles {
		if n := loudCapitals(readRepo(t, f)); n > loudCeiling {
			t.Errorf("%s holds %d loud capitals, want at most %d", f, n, loudCeiling)
		}
	}
}

func TestC2714_019_ScoutPersonaEndsWithAClosingChecklist(t *testing.T) {
	body := dispatchedPersona(t)
	headings := regexp.MustCompile(`(?m)^## .+$`).FindAllString(body, -1)
	if len(headings) == 0 {
		t.Fatal("dispatched scout persona has no ## heading")
	}
	last := headings[len(headings)-1]
	if !regexp.MustCompile(`(?i)^## (closing checklist|before you hand off)`).MatchString(last) {
		t.Errorf("last ## heading of the dispatched scout persona is %q, want a closing checklist", last)
	}
	if !strings.Contains(body[strings.LastIndex(body, last):], "scout-report.md") {
		t.Errorf("the closing checklist does not name the deliverable scout-report.md")
	}
}

func TestC2714_020_ScoutPersonaCarriesTheHeadlessLineOnce(t *testing.T) {
	if n := strings.Count(dispatchedPersona(t), "No one answers questions"); n != 1 {
		t.Errorf("dispatched scout persona carries the headless line %d times, want exactly 1", n)
	}
}

func TestC2714_021_ScoutFilesHaveNoReasoningTriggerOrVagueDepthLine(t *testing.T) {
	banned := regexp.MustCompile(`(?i)double-check|think step by step|think carefully|be thorough|"(reasoning|thinking|trace|thoughts)"\s*:|^#+ .*scratchpad`)
	for _, f := range scoutFiles {
		for i, line := range strings.Split(readRepo(t, f), "\n") {
			if m := banned.FindString(line); m != "" {
				t.Errorf("%s:%d holds %q, a reasoning trigger or vague depth line", f, i+1, m)
			}
		}
	}
}

func TestC2714_022_ScoutPersonaFitsTheLineBudgetAndTheSetShrinks(t *testing.T) {
	if n := lineCount(readRepo(t, scoutPersona)); n > personaLineMax {
		t.Errorf("%s has %d lines, want at most %d", scoutPersona, n, personaLineMax)
	}
	total := 0
	for _, f := range scoutFiles {
		total += lineCount(readRepo(t, f))
	}
	if total >= beforeTotalLine {
		t.Errorf("the three scout files hold %d lines, want fewer than %d", total, beforeTotalLine)
	}
}

func TestC2714_023_ScoutReferenceHasATableOfContents(t *testing.T) {
	ref := readRepo(t, scoutReference)
	if lineCount(ref) <= 100 {
		return
	}
	head := strings.Join(strings.SplitN(ref, "\n", 40), "\n")
	if !regexp.MustCompile(`(?im)^#+ (table of )?contents`).MatchString(head) {
		t.Errorf("%s has more than 100 lines and no table of contents in its first 40 lines", scoutReference)
	}
}

func TestC2714_024_ScoutFilesLinkOnlyToFilesThatExist(t *testing.T) {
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
