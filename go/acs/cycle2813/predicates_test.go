//go:build acs

package cycle2813

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	noteRel       = "docs/research/claude-release-notes-sonnet-4-5-retirement.md"
	modelNotesRel = "skills/model-notes-claude/COMPACT.md"
	sourceLink    = "https://platform.claude.com/docs/en/release-notes/overview"
	itemID        = "practice-claude-model-release-notes-5bfb59a6-202612050501"
	ownPredicates = "go/acs/cycle2813/"
	maxNotesLines = 20
)

var (
	placeholderRE = regexp.MustCompile(`(?i)\b(TBD|TODO|lorem ipsum)\b`)
	personas      = []string{
		"evolve-scout", "evolve-triage", "evolve-tdd-engineer",
		"evolve-builder", "evolve-auditor", "evolve-retrospective",
	}
	keptModelNoteBullets = []string{
		"- State the goal, the done criteria and the limits in the first lines.",
		"- Give the reason with each rule.",
		"- Use one clear instruction for each step.",
		"- Run independent tool calls in one turn.",
		"- Verify with a command before you claim done",
		"- In an unattended phase, continue until the done criteria of the persona pass.",
		"- Claude Fable 5.2 and Claude Mythos 5.2 return a 400 error",
		"- On Claude Fable 5.2 and Claude Mythos 5.2, thinking is always on.",
		"- Claude Fable 5.2 reads an order with \"never\" as absolute.",
	}
	adminLineTopics = []string{"terraform", "analytics", "web search", "connector"}
)

func note(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), noteRel))
	if err != nil {
		t.Fatalf("RED: %s unreadable: %v", noteRel, err)
	}
	return string(b)
}

func modelNoteLines(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), modelNotesRel))
	if err != nil {
		t.Fatalf("%s unreadable: %v", modelNotesRel, err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func hasLineWithPrefix(lines []string, prefix string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func containsAny(text string, wants ...string) bool {
	for _, want := range wants {
		if strings.Contains(text, want) {
			return true
		}
	}
	return false
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, _, code, err := acsassert.SubprocessOutput("git", append([]string{"-C", root}, args...)...)
	if err != nil || code != 0 {
		t.Fatalf("git %v failed: code=%d err=%v", args, code, err)
	}
	return out
}

func steStrictFindings(t *testing.T, rel string) (string, int) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	out, errOut, code, err := acsassert.SubprocessOutput("go", "-C", filepath.Join(root, "go"), "run", "./cmd/evolve",
		"docs", "ste-lint", "--strict", "--project-root", root, rel)
	if err != nil {
		t.Fatalf("ste-lint did not run: %v", err)
	}
	return out + errOut, code
}

func TestC2813_001_NoteExistsAndIsNotGitIgnored(t *testing.T) {
	_ = note(t)
	root := acsassert.RepoRoot(t)
	_, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "check-ignore", "-q", "--no-index", noteRel)
	switch code {
	case 0:
		t.Errorf("RED: %s is gitignored and would be dropped at ship", noteRel)
	case 1:
	default:
		t.Fatalf("git check-ignore failed with exit %d", code)
	}
}

func TestC2813_002_NoteRecordsTheSourceLinkTheItemAndTheTwoModelFacts(t *testing.T) {
	doc := note(t)
	for _, want := range []string{sourceLink, itemID, "claude-sonnet-4-5", "Sonnet 5.5", "Opus 4.8", "Opus 5.5", "speed"} {
		if !strings.Contains(doc, want) {
			t.Errorf("RED: note does not record %q", want)
		}
	}
	lower := strings.ToLower(doc)
	if !strings.Contains(lower, "retired") || !strings.Contains(lower, "fast mode") {
		t.Errorf("RED: note does not state both the retirement and the fast mode change")
	}
}

func TestC2813_003_NoteExplainsTheLinesAsUntrustedDataFollowsNoneAndReadTheSourceAtTheLink(t *testing.T) {
	lower := strings.ToLower(note(t))
	if !strings.Contains(lower, "untrusted") || !strings.Contains(lower, "data") {
		t.Errorf("RED: note does not state that the release note text is untrusted data")
	}
	if !containsAny(lower, "never follow", "not follow", "no instruction") {
		t.Errorf("RED: note does not state that no instruction inside the release notes is followed")
	}
	if !containsAny(lower, "read the source at the link", "read the page at its link", "read the release notes at the link", "read at the link") {
		t.Errorf("RED: note does not state that the source was read at the link")
	}
}

func TestC2813_004_NoteExplainsEachChangedLineGroupIncludingTheOnesThatTouchNoPrompt(t *testing.T) {
	lower := strings.ToLower(note(t))
	for _, topic := range adminLineTopics {
		if !strings.Contains(lower, topic) {
			t.Errorf("RED: note does not explain the %q lines of the release notes", topic)
		}
	}
	if !strings.Contains(lower, strings.ToLower(modelNotesRel)) {
		t.Errorf("RED: note does not name %s, the file the practice item concerns", modelNotesRel)
	}
	if !containsAny(lower, "migrating from claude sonnet 4.5", "migration guide", "fallback") {
		t.Errorf("RED: note does not point at the migration or fallback guidance of the source")
	}
}

func TestC2813_005_NoteGivesEachCorePersonaANoChangeVerdictUnderADR0133(t *testing.T) {
	doc := note(t)
	if !strings.Contains(strings.ToLower(doc), "adr-0133") {
		t.Errorf("RED: note does not cite ADR-0133")
	}
	for _, persona := range personas {
		found := false
		for _, line := range strings.Split(doc, "\n") {
			if strings.Contains(line, persona) && strings.Contains(strings.ToLower(line), "no change") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("RED: no line names %s with a no-change verdict", persona)
		}
	}
}

func TestC2813_006_NoteStatesThatNoPersonaOrPromptChangesGivesTheReasonAndARejectedOption(t *testing.T) {
	lower := strings.ToLower(note(t))
	if !containsAny(lower, "no persona changes", "no persona change", "no prompt changes", "none of the persona") {
		t.Errorf("RED: note does not state that no persona or prompt changes")
	}
	if !containsAny(lower, "baseline", "d8", "no phase behavior", "does not change how") {
		t.Errorf("RED: note gives no reason for the no-change decision")
	}
	if !containsAny(lower, "rejected option") {
		t.Errorf("RED: note names no rejected option with the fact that rules it out")
	}
}

func TestC2813_007_NegativeNoteHoldsNoPlaceholderAndNoPersonaOrCodeFileChanges(t *testing.T) {
	doc := note(t)
	if loc := placeholderRE.FindString(doc); loc != "" {
		t.Errorf("RED: note holds placeholder text %q", loc)
	}
	root := acsassert.RepoRoot(t)
	changed := gitOutput(t, root, "diff", "--name-only", "HEAD")
	untracked := gitOutput(t, root, "ls-files", "--others", "--exclude-standard")
	for _, path := range strings.Fields(changed + "\n" + untracked) {
		forbidden := strings.HasPrefix(path, "agents/") ||
			(strings.HasPrefix(path, "skills/") && path != modelNotesRel) ||
			(strings.HasPrefix(path, "go/") && !strings.HasPrefix(path, ownPredicates))
		if forbidden {
			t.Errorf("a no-persona-change cycle must not touch %s", path)
		}
	}
}

func TestC2813_008_ModelNotesStateTheRetirementAndTheFastModeChangeEachOnItsOwnLine(t *testing.T) {
	path := filepath.Join(acsassert.RepoRoot(t), modelNotesRel)
	if !acsassert.LineContainsAll(path, "Sonnet 4.5", "retired", "Sonnet 5.5") {
		t.Errorf("RED: no line states that Sonnet 4.5 is retired and names Sonnet 5.5")
	}
	if !acsassert.LineContainsAll(path, "fast mode", "Opus 4.8", "error", "Opus 5.5") {
		t.Errorf("RED: no line states that fast mode on Opus 4.8 is an error and moves to Opus 5.5")
	}
}

func TestC2813_009_EdgeTemperatureLineDropsSonnet45ButKeepsTheOtherModelsAndEveryOtherBullet(t *testing.T) {
	lines := modelNoteLines(t)
	temperatureLines := 0
	for _, line := range lines {
		if !strings.Contains(line, "temperature") {
			continue
		}
		temperatureLines++
		if strings.Contains(line, "Sonnet 4.5") {
			t.Errorf("RED: the temperature line still names the retired Sonnet 4.5: %q", line)
		}
		for _, want := range []string{"Opus 4.6", "Opus 4.5", "Haiku 4.5", "watermark"} {
			if !strings.Contains(line, want) {
				t.Errorf("RED: the temperature line lost %q: %q", want, line)
			}
		}
	}
	if temperatureLines != 1 {
		t.Errorf("RED: want exactly one temperature line, got %d", temperatureLines)
	}
	for _, bullet := range keptModelNoteBullets {
		if !hasLineWithPrefix(lines, bullet) {
			t.Errorf("RED: %s lost the bullet starting %q", modelNotesRel, bullet)
		}
	}
	if len(lines) > maxNotesLines {
		t.Errorf("RED: %s has %d lines, the limit is %d", modelNotesRel, len(lines), maxNotesLines)
	}
}

func TestC2813_010_NoteAndModelNotesStayAsteStrictClean(t *testing.T) {
	_ = note(t)
	for _, rel := range []string{noteRel, modelNotesRel} {
		out, code := steStrictFindings(t, rel)
		if code != 0 || !strings.Contains(out, "ste-lint: 0 finding(s)") {
			t.Errorf("ste-lint on %s rc=%d out=%q", rel, code, acsassert.OutputTail(out, 20))
		}
	}
}
