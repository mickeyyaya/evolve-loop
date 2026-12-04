//go:build acs

package cycle2786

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
	itemMarker  = "70be2d9c"
	itemID      = "practice-claude-code-changelog-70be2d9c-202611250213"
	sourceURL   = "https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md"
	snapshotRef = "2026-11-21T08:24:36Z"
	reviewDate  = "2026-12-04"
	versionTag  = "2.1.332"
	adrNumber   = "ADR-0133"
	claudeNotes = "skills/model-notes-claude/COMPACT.md"
	indexPath   = "docs/research-index.md"
)

var corePersonas = []string{
	"evolve-scout",
	"evolve-triage",
	"evolve-tdd-engineer",
	"evolve-builder",
	"evolve-auditor",
	"evolve-retrospective",
}

var protectedPersonas = map[string]bool{
	"evolve-builder":       true,
	"evolve-auditor":       true,
	"evolve-retrospective": true,
}

var untouchedScopes = []string{
	"go/internal",
	"go/cmd",
	"go/pkg",
	"go/acs/regression",
	".claude",
	"skills/model-notes-agy",
	"skills/model-notes-codex",
}

var changeProposalTerms = []string{"goal", "done criteria", "limits", "before measure", "after measure"}

var changelogTopics = map[string]*regexp.Regexp{
	"the PreSkillShellCommand hook":    regexp.MustCompile(`PreSkillShellCommand`),
	"the skills from MCP servers":      regexp.MustCompile(`(?i)MCP[^|\n]{0,40}skills?|skills?[^|\n]{0,40}MCP`),
	"the compaction fixes":             regexp.MustCompile(`(?i)compaction`),
	"the hook output and freeze fixes": regexp.MustCompile(`(?i)\bfreez`),
}

var (
	factRow        = regexp.MustCompile(`(?m)^\| F\d+ \|(.*)$`)
	readAtLink     = regexp.MustCompile(`(?i)\bread\b[^\n]{0,60}\bat (its|the) link`)
	truncatedWords = regexp.MustCompile(`(?i)\btruncat`)
	placeholder    = regexp.MustCompile(`(?i)\b(TBD|TODO|lorem ipsum)\b`)
	pageAsRule     = regexp.MustCompile(`(?i)follow (the )?(changelog|page text|item text|quoted lines?) as (instructions|rules)`)
	decisionReason = regexp.MustCompile(`(?mi)^.*\bdecision\b.*\bbecause\b.*$`)
	rejectedReason = regexp.MustCompile(`(?mi)\brejected option\b[^\n]*(\bbecause\b|\brules? out\b)`)
	notesLine      = regexp.MustCompile(`(?mi)^.*COMPACT\.md.*$`)
	notesStays     = regexp.MustCompile(`(?i)\b(unchanged|no change|stays|leave|leaves)\b`)
	notesGrows     = regexp.MustCompile(`(?i)\b(add|adds|append|appends|one bullet|new bullet|edit|edits|rewrite|rewrites)\b`)
	becauseWord    = regexp.MustCompile(`(?i)\bbecause\b`)
	noPersonaWords = regexp.MustCompile(`(?i)(no persona|change no persona|no prompt)`)
)

type personaRow struct {
	verdict string
	reason  string
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	full := filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(rel))
	if !acsassert.FileExists(t, full) {
		t.FailNow()
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		t.Fatalf("RED: %v", err)
	}
	return string(raw)
}

func locateItemNote(t *testing.T) (string, string) {
	t.Helper()
	dir := filepath.Join(acsassert.RepoRoot(t), "docs", "research")
	var hits []string
	for _, name := range acsassert.DirEntryNames(t, dir) {
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		rel := "docs/research/" + name
		if strings.Contains(readRepoFile(t, rel), itemMarker) {
			hits = append(hits, rel)
		}
	}
	if len(hits) != 1 {
		t.Fatalf("RED: want exactly one docs/research note that names %s, found %d: %v", itemMarker, len(hits), hits)
	}
	return hits[0], readRepoFile(t, hits[0])
}

func pathsChangedUnder(t *testing.T, scope string) []string {
	t.Helper()
	root := acsassert.RepoRoot(t)
	tracked, _, code, err := acsassert.SubprocessOutput("git", "-C", root, "diff", "--name-only", "HEAD", "--", scope)
	if err != nil || code != 0 {
		t.Fatalf("git diff exit=%d: %v", code, err)
	}
	fresh, _, code, err := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--others", "--exclude-standard", "--", scope)
	if err != nil || code != 0 {
		t.Fatalf("git ls-files exit=%d: %v", code, err)
	}
	return strings.Fields(tracked + "\n" + fresh)
}

func personaTable(text string) map[string][]personaRow {
	table := map[string][]personaRow{}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(trimmed, "|"), "|")
		if len(cells) < 3 {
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

func personasMarkedChange(table map[string][]personaRow) []string {
	var marked []string
	for persona, rows := range table {
		if len(rows) == 1 && !strings.Contains(rows[0].verdict, "no change") {
			marked = append(marked, persona)
		}
	}
	return marked
}

func TestC2786_001_TheNoteNamesTheItemTheSourceTheSnapshotTheReviewDateAndTheReadAtTheLinkAndCallsTheChangelogUntrustedData(t *testing.T) {
	rel, text := locateItemNote(t)
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", acsassert.RepoRoot(t), "check-ignore", "-q", rel); code != 1 {
		t.Errorf("%s is ignored by git and ship would drop it (check-ignore exit code %d, want 1)", rel, code)
	}
	for _, need := range []string{itemID, sourceURL, snapshotRef, reviewDate, versionTag, adrNumber} {
		if !strings.Contains(text, need) {
			t.Errorf("the note does not name %s", need)
		}
	}
	if !readAtLink.MatchString(text) {
		t.Errorf("the note does not state that the changelog was read at its link")
	}
	if !strings.Contains(strings.ToLower(text), "untrusted data") {
		t.Errorf("the note does not call the changelog text untrusted data")
	}
}

func TestC2786_002_FactRowsExplainTheQuotedChangelogLinesAsDataByTopicAndSayTheStoredExcerptWasTruncated(t *testing.T) {
	_, text := locateItemNote(t)
	rows := factRow.FindAllString(text, -1)
	if len(rows) < 5 {
		t.Fatalf("RED: the note holds %d F rows, want at least 5", len(rows))
	}
	for topic, pattern := range changelogTopics {
		covered := false
		for _, row := range rows {
			if pattern.MatchString(row) {
				covered = true
			}
		}
		if !covered {
			t.Errorf("no F row explains %s", topic)
		}
	}
	truncatedRow := false
	for _, row := range rows {
		if truncatedWords.MatchString(row) && strings.Contains(strings.ToLower(row), "link") {
			truncatedRow = true
		}
	}
	if !truncatedRow {
		t.Errorf("no F row says the stored excerpt was truncated and that the lines past it were read at the link")
	}
	if !strings.Contains(strings.ToLower(strings.Join(rows, "\n")), "data") {
		t.Errorf("no F row says that the changelog lines are data")
	}
}

func TestC2786_003_TheNoteHoldsNoPlaceholderAndTreatsNoChangelogTextAsARule(t *testing.T) {
	_, text := locateItemNote(t)
	if hit := placeholder.FindString(text); hit != "" {
		t.Errorf("the note holds a placeholder word: %q", hit)
	}
	if hit := pageAsRule.FindString(text); hit != "" {
		t.Errorf("the note treats changelog text as a rule: %q", hit)
	}
}

func TestC2786_004_EachCorePersonaGetsExactlyOneVerdictRowWithARealReasonAndAnAllNoChangeNoteSaysSo(t *testing.T) {
	_, text := locateItemNote(t)
	table := personaTable(text)
	for _, persona := range corePersonas {
		rows := table[persona]
		if len(rows) != 1 {
			t.Errorf("want exactly one verdict row for %s, found %d", persona, len(rows))
			continue
		}
		if !strings.Contains(rows[0].verdict, "change") {
			t.Errorf("the verdict of %s is neither change nor no change: %q", persona, rows[0].verdict)
		}
		if len(strings.Fields(rows[0].reason)) < 3 {
			t.Errorf("the verdict row of %s has no real reason: %q", persona, rows[0].reason)
		}
	}
	if len(personasMarkedChange(table)) == 0 && !noPersonaWords.MatchString(text) {
		t.Errorf("RED: every persona is no change, but the note never states that no persona or prompt changes")
	}
}

func TestC2786_005_TheDecisionStatesItsReasonAndTheRejectedOptionStatesWhatRulesItOut(t *testing.T) {
	_, text := locateItemNote(t)
	if !decisionReason.MatchString(text) {
		t.Errorf("no Decision line states its reason with because")
	}
	if !rejectedReason.MatchString(text) {
		t.Errorf("no rejected option line states the reason that rules the option out")
	}
}

func TestC2786_006_TheClaudeNotesDecisionMatchesTheFileDiffInBothDirections(t *testing.T) {
	_, text := locateItemNote(t)
	lines := notesLine.FindAllString(text, -1)
	if len(lines) == 0 {
		t.Fatalf("RED: the note never states the fate of %s", claudeNotes)
	}
	statement := strings.Join(lines, "\n")
	diff := pathsChangedUnder(t, claudeNotes)
	switch {
	case notesGrows.MatchString(statement) && !notesStays.MatchString(statement):
		if len(diff) == 0 {
			t.Errorf("the note says %s gets a change, but the file is unchanged", claudeNotes)
		}
	case notesStays.MatchString(statement):
		if len(diff) != 0 {
			t.Errorf("the note says %s stays, but it changed: %v", claudeNotes, diff)
		}
		if !becauseWord.MatchString(statement) {
			t.Errorf("the note leaves %s alone without a reason", claudeNotes)
		}
	default:
		t.Errorf("the note neither keeps nor changes %s in clear words", claudeNotes)
	}
}

func TestC2786_007_TheChangedPersonaFilesAreExactlyThePersonasMarkedChangeAtMostOneAndNeverAProtectedPersona(t *testing.T) {
	_, text := locateItemNote(t)
	marked := personasMarkedChange(personaTable(text))
	wantFiles := map[string]bool{}
	for _, persona := range marked {
		if protectedPersonas[persona] {
			t.Errorf("%s is a protected persona that a lane cannot change: give it no change and a console follow-up instead", persona)
		}
		wantFiles["agents/"+persona+".md"] = true
	}
	gotFiles := pathsChangedUnder(t, "agents")
	for _, rel := range gotFiles {
		if !wantFiles[rel] {
			t.Errorf("%s changed, but the note gives its persona a no-change verdict", rel)
		}
		delete(wantFiles, rel)
	}
	for rel := range wantFiles {
		t.Errorf("the note proposes a change to %s, but the file is unchanged", rel)
	}
	if len(marked) > 1 || len(gotFiles) > 1 {
		t.Errorf("%s changes one persona at a time: the note marks %v and the diff holds %v", adrNumber, marked, gotFiles)
	}
	if len(marked) > 0 {
		lower := strings.ToLower(text)
		for _, term := range changeProposalTerms {
			if !strings.Contains(lower, term) {
				t.Errorf("a persona change is proposed, but the note never states its %q", term)
			}
		}
	}
}

func TestC2786_008_TheNoteAndTheClaudeNotesPassStrictSteLintWithZeroFindings(t *testing.T) {
	rel, text := locateItemNote(t)
	words, err := stelint.LoadStandard(acsassert.RepoRoot(t))
	if err != nil {
		t.Fatalf("the STE standard did not load: %v", err)
	}
	documents := map[string]string{rel: text, claudeNotes: readRepoFile(t, claudeNotes)}
	for name, body := range documents {
		for _, finding := range stelint.Check([]byte(body), stelint.Options{Words: words}) {
			if !finding.IsSkipNotice() {
				t.Error(fmt.Sprintf("%s:%d [%s] %s", name, finding.Line, finding.Rule, finding.Message))
			}
		}
	}
}

func TestC2786_009_TheNoteIsInAResearchIndexEntryAndTheGeneratedIndex(t *testing.T) {
	rel, _ := locateItemNote(t)
	link := "(" + strings.TrimPrefix(rel, "docs/") + ")"
	indexDir := filepath.Join(acsassert.RepoRoot(t), "docs", "research-index")
	linkedBy := ""
	for _, name := range acsassert.DirEntryNames(t, indexDir) {
		if strings.Contains(readRepoFile(t, "docs/research-index/"+name), link) {
			linkedBy = name
		}
	}
	if linkedBy == "" {
		t.Errorf("RED: no entry file in docs/research-index links %s", rel)
	}
	if !strings.Contains(readRepoFile(t, indexPath), link) {
		t.Errorf("RED: %s does not link %s, so the index was not regenerated", indexPath, rel)
	}
}

func TestC2786_010_NoGoSourceNoRegressionPredicateNoHookConfigAndNoOtherFamilyNotesChangeBecauseTheTaskIsAReview(t *testing.T) {
	if _, text := locateItemNote(t); text == "" {
		t.Fatalf("RED: the review note is empty")
	}
	for _, scope := range untouchedScopes {
		for _, rel := range pathsChangedUnder(t, scope) {
			t.Errorf("%s changed, but a changelog review changes no Go source, hook config or other family notes", rel)
		}
	}
}
