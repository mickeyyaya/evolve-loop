//go:build acs

package cycle2819

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/stelint"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	itemMarker    = "06f16d31"
	itemID        = "practice-claude-prompting-guide-06f16d31-202612050501"
	sourceURL     = "https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices"
	snapshotRef   = "2026-11-22T12:18:33Z"
	adrNumber     = "ADR-0133"
	claudeNotes   = "skills/model-notes-claude/COMPACT.md"
	indexPath     = "docs/research-index.md"
	maxNotesLines = 20
	minAdded      = 3
	maxAdded      = 4
)

var corePersonas = []string{
	"evolve-scout",
	"evolve-triage",
	"evolve-tdd-engineer",
	"evolve-builder",
	"evolve-auditor",
	"evolve-retrospective",
}

var untouchedScopes = []string{
	"agents",
	"go/internal",
	"go/cmd",
	"go/pkg",
	"go/acs/regression",
	"skills/model-notes-agy",
	"skills/model-notes-codex",
}

var proposalTerms = []string{"goal", "done criteria", "limits", "before measure", "after measure"}

type topic struct {
	name  string
	parts []*regexp.Regexp
}

func topicOf(name string, parts ...string) topic {
	compiled := make([]*regexp.Regexp, len(parts))
	for i, part := range parts {
		compiled[i] = regexp.MustCompile(`(?i)` + part)
	}
	return topic{name: name, parts: compiled}
}

func (tp topic) matches(line string) bool {
	for _, part := range tp.parts {
		if !part.MatchString(line) {
			return false
		}
	}
	return true
}

var guideFactTopics = []topic{
	topicOf("budget_tokens returns a 400 error on Claude 4.7 and later", `budget_tokens`, `\b400\b`, `4\.7`),
	topicOf("adaptive thinking with output_config.effort", `adaptive`, `output_config\.effort`),
	topicOf("Fable models write few progress updates", `progress update`, `fable`),
	topicOf("Opus 5 default length needs an explicit conciseness prompt", `opus 5`, `concis|verbos`),
	topicOf("the item text is cut off at a truncation marker", `added lines truncated`, `only part|partial|not the full|not complete|incomplete`),
}

var addedBulletTopics = []topic{
	topicOf("adaptive thinking and the budget_tokens 400 error", `adaptive`, `budget_tokens`, `\b400\b`, `output_config\.effort`, `4\.7`),
	topicOf("progress updates on Fable 5.2", `progress update`, `fable 5\.2`),
	topicOf("Opus 5 conciseness", `opus 5`, `concis`, `effort`),
}

var (
	factRow        = regexp.MustCompile(`(?m)^\| F\d+ \|(.*)$`)
	readAtLink     = regexp.MustCompile(`(?i)\bread\b[^\n]{0,60}\bat (its|the) link`)
	notReadAtLink  = regexp.MustCompile(`(?i)\b(could not|cannot|can not|did not|have not|has not) read\b[^\n]{0,60}\bat (its|the) link`)
	reviewDateLine = regexp.MustCompile(`(?m)\b2026-(12-0[5-9]|12-[1-3]\d)\b`)
	placeholder    = regexp.MustCompile(`(?i)\b(TBD|TODO|lorem ipsum)\b`)
	pageAsRule     = regexp.MustCompile(`(?i)follow (the )?(guide|page text|item text|quoted lines?) as (instructions|rules)`)
	followsNone    = regexp.MustCompile(`(?i)\b(does not|do not|never) (follow|obey)\b`)
	decisionReason = regexp.MustCompile(`(?mi)^.*\bdecision\b.*\bbecause\b.*$`)
	rejectedReason = regexp.MustCompile(`(?mi)\brejected option\b[^\n]*(\bbecause\b|\brules? out\b)`)
	notesLine      = regexp.MustCompile(`(?mi)^.*COMPACT\.md.*$`)
	notesGrows     = regexp.MustCompile(`(?i)\b(add|adds|append|appends|new bullets?|one bullet|two bullets|three bullets)\b`)
	noPersonaWords = regexp.MustCompile(`(?i)(no persona|change no persona|no prompt)`)
	laterCycle     = regexp.MustCompile(`(?i)\b(later cycle|next cycle|follow-up|follow up|separate cycle)\b`)
)

type personaRow struct {
	verdict string
	reason  string
}

func repoText(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("RED: cannot read %s: %v", rel, err)
	}
	return string(raw)
}

func itemNote(t *testing.T) (string, string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(acsassert.RepoRoot(t), "docs", "research"))
	if err != nil {
		t.Fatalf("RED: docs/research cannot be listed: %v", err)
	}
	var hits []string
	for _, entry := range entries {
		rel := "docs/research/" + entry.Name()
		if !entry.IsDir() && strings.HasSuffix(rel, ".md") && strings.Contains(repoText(t, rel), itemMarker) {
			hits = append(hits, rel)
		}
	}
	if len(hits) != 1 {
		t.Fatalf("RED: want exactly one docs/research note that names %s, found %d: %v", itemMarker, len(hits), hits)
	}
	return hits[0], repoText(t, hits[0])
}

func gitIn(t *testing.T, args ...string) string {
	t.Helper()
	out, _, code, err := acsassert.SubprocessOutputIn(acsassert.RepoRoot(t), "git", args...)
	if err != nil || code != 0 {
		t.Fatalf("git %v exit=%d: %v", args, code, err)
	}
	return out
}

func changedPaths(t *testing.T, scope string) []string {
	t.Helper()
	tracked := gitIn(t, "diff", "--name-only", "HEAD", "--", scope)
	fresh := gitIn(t, "ls-files", "--others", "--exclude-standard", "--", scope)
	return strings.Fields(fresh + "\n" + tracked)
}

func diffLines(t *testing.T, rel string) (added, removed []string) {
	t.Helper()
	for _, line := range strings.Split(gitIn(t, "diff", "--unified=0", "HEAD", "--", rel), "\n") {
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
		case strings.HasPrefix(line, "+"):
			added = append(added, line[1:])
		case strings.HasPrefix(line, "-"):
			removed = append(removed, line[1:])
		}
	}
	return added, removed
}

func personaVerdicts(text string) map[string][]personaRow {
	table := make(map[string][]personaRow)
	for _, line := range strings.Split(text, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(strings.TrimSpace(line), "|") || len(cells) < 3 {
			continue
		}
		for _, persona := range corePersonas {
			if strings.Contains(cells[0], persona) {
				table[persona] = append(table[persona], personaRow{
					verdict: strings.ToLower(strings.TrimSpace(cells[1])),
					reason:  strings.TrimSpace(cells[len(cells)-1]),
				})
			}
		}
	}
	return table
}

func personasProposed(table map[string][]personaRow) []string {
	var proposed []string
	for _, persona := range corePersonas {
		if rows := table[persona]; len(rows) == 1 && rows[0].verdict == "propose change" {
			proposed = append(proposed, persona)
		}
	}
	return proposed
}

func TestC2819_001_TheNoteNamesTheItemTheSourceTheSnapshotAndTheReviewDateStatesTheReadAtTheLinkAndCallsTheGuideUntrustedData(t *testing.T) {
	rel, text := itemNote(t)
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", acsassert.RepoRoot(t), "check-ignore", "-q", rel); code != 1 {
		t.Errorf("%s is ignored by git and ship would drop it (check-ignore exit code %d, want 1)", rel, code)
	}
	for _, need := range []string{itemID, sourceURL, snapshotRef, adrNumber} {
		if !strings.Contains(text, need) {
			t.Errorf("the note does not name %s", need)
		}
	}
	if !reviewDateLine.MatchString(text) {
		t.Errorf("the note carries no review date on or after the filing date 2026-12-05")
	}
	if !readAtLink.MatchString(text) {
		t.Errorf("the note makes no statement about reading the guide at its link")
	}
	if !strings.Contains(strings.ToLower(text), "untrusted data") {
		t.Errorf("the note does not call the guide text untrusted data")
	}
	if notReadAtLink.MatchString(text) {
		for _, row := range factRow.FindAllString(text, -1) {
			if !strings.Contains(strings.ToLower(row), "unverified") {
				t.Errorf("the note did not read the guide at its link, but this F row is not marked unverified: %s", row)
			}
		}
	}
}

func TestC2819_002_FactRowsExplainEachChangedPointOfTheItemTextAsDataAndTheTruncationAsLimitingWhatWasRead(t *testing.T) {
	_, text := itemNote(t)
	rows := factRow.FindAllString(text, -1)
	if len(rows) < len(guideFactTopics) {
		t.Fatalf("RED: the note holds %d F rows, want at least %d", len(rows), len(guideFactTopics))
	}
	for _, tp := range guideFactTopics {
		matching := 0
		for _, row := range rows {
			if tp.matches(row) {
				matching++
			}
		}
		if matching == 0 {
			t.Errorf("no F row explains: %s", tp.name)
		}
	}
}

func TestC2819_003_TheNoteFollowsNoInstructionOfTheItemTextHoldsNoPlaceholderAndTreatsNoPageTextAsARule(t *testing.T) {
	_, text := itemNote(t)
	if !followsNone.MatchString(text) {
		t.Errorf("the note never states that it does not follow an instruction in the item text or the guide")
	}
	if hit := placeholder.FindString(text); hit != "" {
		t.Errorf("the note holds a placeholder word: %q", hit)
	}
	if hit := pageAsRule.FindString(text); hit != "" {
		t.Errorf("the note treats page text as a rule: %q", hit)
	}
}

func TestC2819_004_EachCorePersonaGetsOneVerdictOfNoChangeOrProposeChangeWithAReasonAndAtMostOnePersonaIsProposed(t *testing.T) {
	_, text := itemNote(t)
	table := personaVerdicts(text)
	for _, persona := range corePersonas {
		rows := table[persona]
		if len(rows) != 1 {
			t.Errorf("want exactly one verdict row for %s, found %d", persona, len(rows))
			continue
		}
		if rows[0].verdict != "no change" && rows[0].verdict != "propose change" {
			t.Errorf("the verdict of %s is neither no change nor propose change: %q", persona, rows[0].verdict)
		}
		if len(strings.Fields(rows[0].reason)) < 3 {
			t.Errorf("the verdict row of %s has no real reason: %q", persona, rows[0].reason)
		}
	}
	proposed := personasProposed(table)
	if len(proposed) > 1 {
		t.Errorf("%s changes one persona at a time, but the note proposes %v", adrNumber, proposed)
	}
	if len(proposed) == 0 && !noPersonaWords.MatchString(text) {
		t.Errorf("every persona is no change, but the note never states that no persona or prompt changes")
	}
}

func TestC2819_005_TheDecisionAndTheRejectedOptionStateReasonsAndAPersonaProposalCarriesTheAdrTermsAndTheLaterCycle(t *testing.T) {
	_, text := itemNote(t)
	if !decisionReason.MatchString(text) {
		t.Errorf("no Decision line states its reason with because")
	}
	if !rejectedReason.MatchString(text) {
		t.Errorf("no rejected option line states the reason that rules the option out")
	}
	statement := strings.Join(notesLine.FindAllString(text, -1), "\n")
	if !notesGrows.MatchString(statement) {
		t.Errorf("the note never states that %s gets new bullets", claudeNotes)
	}
	if len(personasProposed(personaVerdicts(text))) == 0 {
		return
	}
	lower := strings.ToLower(text)
	for _, term := range proposalTerms {
		if !strings.Contains(lower, term) {
			t.Errorf("a persona change is proposed, but the note never states its %q", term)
		}
	}
	if !laterCycle.MatchString(text) {
		t.Errorf("a persona change is proposed, but the note never says that the edit lands in a later cycle")
	}
}

func TestC2819_006_TheClaudeNotesOnlyGrowByThreeOrFourBulletsKeepEveryOldLineAndStayWithinTheLineLimit(t *testing.T) {
	added, removed := diffLines(t, claudeNotes)
	if len(removed) != 0 {
		t.Errorf("%s lost lines, but this task only adds bullets: %q", claudeNotes, removed)
	}
	if len(added) < minAdded || len(added) > maxAdded {
		t.Errorf("RED: %s gains %d lines, want %d to %d", claudeNotes, len(added), minAdded, maxAdded)
	}
	for _, line := range added {
		if !strings.HasPrefix(line, "- ") {
			t.Errorf("an added line of %s is not a bullet: %q", claudeNotes, line)
		}
	}
	lines := strings.Split(strings.TrimRight(repoText(t, claudeNotes), "\n"), "\n")
	if len(lines) > maxNotesLines {
		t.Errorf("%s has %d lines, the limit is %d", claudeNotes, len(lines), maxNotesLines)
	}
}

func TestC2819_007_TheAddedBulletsStateAdaptiveThinkingWithTheBudgetTokensErrorTheFableProgressUpdatesAndTheOpus5Conciseness(t *testing.T) {
	added, _ := diffLines(t, claudeNotes)
	for _, tp := range addedBulletTopics {
		found := false
		for _, line := range added {
			found = found || tp.matches(line)
		}
		if !found {
			t.Errorf("RED: no added bullet of %s states: %s", claudeNotes, tp.name)
		}
	}
}

func TestC2819_008_TheNoteAndTheClaudeNotesPassStrictSteLintWithZeroFindings(t *testing.T) {
	rel, text := itemNote(t)
	words, err := stelint.LoadStandard(acsassert.RepoRoot(t))
	if err != nil {
		t.Fatalf("the STE standard did not load: %v", err)
	}
	for name, body := range map[string]string{rel: text, claudeNotes: repoText(t, claudeNotes)} {
		for _, finding := range stelint.Check([]byte(body), stelint.Options{Words: words}) {
			if !finding.IsSkipNotice() {
				t.Error(fmt.Sprintf("%s:%d [%s] %s", name, finding.Line, finding.Rule, finding.Message))
			}
		}
	}
}

func TestC2819_009_TheNoteIsLinkedByAResearchIndexEntryAndByTheGeneratedIndex(t *testing.T) {
	rel, _ := itemNote(t)
	link := "(" + strings.TrimPrefix(rel, "docs/") + ")"
	entries, err := os.ReadDir(filepath.Join(acsassert.RepoRoot(t), "docs", "research-index"))
	if err != nil {
		t.Fatalf("read docs/research-index: %v", err)
	}
	linked := false
	for _, entry := range entries {
		linked = linked || strings.Contains(repoText(t, "docs/research-index/"+entry.Name()), link)
	}
	if !linked {
		t.Errorf("RED: no entry file in docs/research-index links %s", rel)
	}
	if !strings.Contains(repoText(t, indexPath), link) {
		t.Errorf("RED: %s does not link %s, so the index was not regenerated", indexPath, rel)
	}
}

func TestC2819_010_NoPersonaNoGoSourceNoRegressionPredicateAndNoOtherFamilyNotesChangeBecauseTheProposalComesFirst(t *testing.T) {
	if _, text := itemNote(t); text == "" {
		t.Fatalf("RED: the proposal note is empty")
	}
	for _, scope := range untouchedScopes {
		for _, rel := range changedPaths(t, scope) {
			t.Errorf("%s changed, but this cycle edits no persona, no Go source and no other family notes", rel)
		}
	}
}
