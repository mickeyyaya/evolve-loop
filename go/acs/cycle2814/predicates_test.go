//go:build acs

package cycle2814

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/stelint"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	notesPath     = "skills/model-notes-agy/COMPACT.md"
	sourceURL     = "https://ai.google.dev/gemini-api/docs/prompting-strategies"
	bulletPrefix  = "- Cycle 2814 reviewed"
	adrNumber     = "ADR-0133"
	notesByteCeil = 24000
)

var (
	noChangeVerdict = regexp.MustCompile(`(?i)no persona changes under ADR-0133, because ([^.\n]+)\.`)
	personaName     = regexp.MustCompile(`evolve-[a-z][a-z-]*`)
	reasonAnchor    = regexp.MustCompile(`(?i)\b(thinking|prompt)\b`)
	staleCopyMarks  = []string{"header links", "aistudio.google.com", "docs index", "Docs MCP"}
	proposalFields  = []string{"goal", "done criteria", "limit", "before", "after"}
)

func notesText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(notesPath)))
	if err != nil {
		t.Fatalf("RED: read %s: %v", notesPath, err)
	}
	return string(raw)
}

func reviewBullet(t *testing.T) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(notesText(t), "\n") {
		if strings.HasPrefix(line, bulletPrefix) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("RED: want exactly one line that starts with %q in %s, got %d", bulletPrefix, notesPath, len(found))
	}
	return found[0]
}

func headLines(t *testing.T) []string {
	t.Helper()
	out, _, code, err := acsassert.SubprocessOutput("git", "-C", acsassert.RepoRoot(t), "show", "HEAD:"+notesPath)
	if err != nil || code != 0 {
		t.Fatalf("git show HEAD:%s exit=%d: %v", notesPath, code, err)
	}
	var kept []string
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if !strings.HasPrefix(line, bulletPrefix) {
			kept = append(kept, line)
		}
	}
	return kept
}

func changedAgentFiles(t *testing.T) []string {
	t.Helper()
	out, _, code, err := acsassert.SubprocessOutput("git", "-C", acsassert.RepoRoot(t), "status", "--porcelain", "--", "agents")
	if err != nil || code != 0 {
		t.Fatalf("git status exit=%d: %v", code, err)
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line != "" {
			files = append(files, strings.TrimSuffix(filepath.Base(strings.TrimSpace(line[2:])), ".md"))
		}
	}
	sort.Strings(files)
	return files
}

func namedPersonas(bullet string) []string {
	seen := map[string]bool{}
	var names []string
	for _, name := range personaName.FindAllString(bullet, -1) {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func TestC2814_001_TheNotesHoldOneReviewBulletThatCitesTheSourceAndReadsItAtTheLink(t *testing.T) {
	bullet := reviewBullet(t)
	if !strings.Contains(bullet, sourceURL) {
		t.Errorf("the bullet does not cite %s", sourceURL)
	}
	if !strings.Contains(strings.ToLower(bullet), "at the link") {
		t.Errorf("the bullet does not say that the source was read at the link")
	}
	if !strings.Contains(strings.ToLower(bullet), "as data") {
		t.Errorf("the bullet does not say that the lines are read as data")
	}
}

func TestC2814_002_TheBulletExplainsTheThinkingTextLineAsDataAndIsNotACopyOfTheEarlierReview(t *testing.T) {
	bullet := reviewBullet(t)
	for _, want := range []string{"Gemini 3 and 4", "thinking"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the bullet does not explain the item line: %q is missing", want)
		}
	}
	for _, mark := range staleCopyMarks {
		if strings.Contains(bullet, mark) {
			t.Errorf("the bullet repeats %q from the cycle 2445 review instead of explaining this item", mark)
		}
	}
}

func TestC2814_003_TheBulletStatesTheAdr0133VerdictWithAReasonOrProposesTheChange(t *testing.T) {
	bullet := reviewBullet(t)
	if !strings.Contains(bullet, adrNumber) {
		t.Fatalf("the bullet does not cite %s", adrNumber)
	}
	if match := noChangeVerdict.FindStringSubmatch(bullet); match != nil {
		reason := match[1]
		if words := len(strings.Fields(reason)); words < 5 {
			t.Errorf("the no-change reason has %d words, want at least 5: %q", words, reason)
		}
		if !reasonAnchor.MatchString(reason) {
			t.Errorf("the no-change reason names neither thinking text nor the prompt: %q", reason)
		}
		return
	}
	if len(namedPersonas(bullet)) == 0 {
		t.Fatalf("the bullet states neither %q nor a persona to change", "No persona changes under "+adrNumber+", because ...")
	}
	lower := strings.ToLower(bullet)
	for _, field := range proposalFields {
		if !strings.Contains(lower, field) {
			t.Errorf("a persona change is proposed but the bullet lacks %q (ADR-0133 fix text)", field)
		}
	}
}

func TestC2814_004_TheAgentsFilesMatchTheVerdictOfTheBullet(t *testing.T) {
	bullet := reviewBullet(t)
	changed := changedAgentFiles(t)
	var want []string
	if !noChangeVerdict.MatchString(bullet) {
		want = namedPersonas(bullet)
	}
	if strings.Join(changed, ",") != strings.Join(want, ",") {
		t.Errorf("the agents/ files changed %v, the verdict of the bullet implies %v", changed, want)
	}
}

func TestC2814_005_TheNotesKeepEveryEarlierLineAddOneBulletStayUnderTheCeilingAndPassTheSentenceLint(t *testing.T) {
	text := notesText(t)
	reviewBullet(t)
	var current []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if !strings.HasPrefix(line, bulletPrefix) {
			current = append(current, line)
		}
	}
	earlier := headLines(t)
	if strings.Join(current, "\n") != strings.Join(earlier, "\n") {
		t.Errorf("the earlier lines of %s changed: %d lines now, %d at HEAD", notesPath, len(current), len(earlier))
	}
	if size := len(text); size >= notesByteCeil {
		t.Errorf("%s has %d bytes, the ceiling is %d", notesPath, size, notesByteCeil)
	}
	root := acsassert.RepoRoot(t)
	words, err := stelint.LoadStandard(root)
	if err != nil {
		t.Fatalf("load the STE standard: %v", err)
	}
	for _, finding := range stelint.Check([]byte(text), stelint.Options{Words: words}) {
		if !finding.IsSkipNotice() {
			t.Errorf("STE finding: %s line %d %s: %q", notesPath, finding.Line, finding.Rule, fmt.Sprint(finding.Excerpt))
		}
	}
}
