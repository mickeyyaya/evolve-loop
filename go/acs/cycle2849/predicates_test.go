//go:build acs

package cycle2849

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
	bulletPrefix  = "- Cycle 2849 reviewed"
	adrNumber     = "ADR-0133"
	notesByteCeil = 24000
	changedURL    = "https://aistudio.google.com/docs/agent-setup-prompt.md"
)

var (
	noChangeVerdict = regexp.MustCompile(`(?i)no persona changes under ADR-0133, because ([^.\n]+)\.`)
	personaName     = regexp.MustCompile(`evolve-[a-z][a-z-]*`)
	reasonAnchor    = regexp.MustCompile(`(?i)\b(setup|link|prompt|prompting)\b`)
	staleCopyMarks  = []string{"Gemini 3 and 4", "Think very hard", "Docs MCP", "docs index", "coding-agents.md"}
	proposalFields  = []string{"goal", "done criteria", "limit", "before", "after"}
)

func TestC2849_001_TheNotesHoldOneReviewBulletThatCitesTheSourceAndReadsItAtTheLink(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(notesPath)))
	if err != nil {
		t.Fatalf("RED: read %s: %v", notesPath, err)
	}
	var bullets []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, bulletPrefix) {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one line that starts with %q in %s, got %d", bulletPrefix, notesPath, len(bullets))
	}
	bullet := bullets[0]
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

func TestC2849_002_TheBulletExplainsTheAgentSetupLinkLineAsDataAndIsNotACopyOfAnEarlierReview(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(notesPath)))
	if err != nil {
		t.Fatalf("RED: read %s: %v", notesPath, err)
	}
	var bullets []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, bulletPrefix) {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one line that starts with %q in %s, got %d", bulletPrefix, notesPath, len(bullets))
	}
	bullet := bullets[0]
	if !strings.Contains(bullet, changedURL) {
		t.Errorf("the bullet does not explain the item line: %q is missing", changedURL)
	}
	if !strings.Contains(strings.ToLower(bullet), "agent setup") {
		t.Errorf("the bullet does not name the changed line: step-by-step agent setup instructions")
	}
	for _, mark := range staleCopyMarks {
		if strings.Contains(bullet, mark) {
			t.Errorf("the bullet repeats %q from an earlier review instead of explaining this item", mark)
		}
	}
}

func TestC2849_003_TheBulletStatesTheAdr0133VerdictWithAReasonOrProposesTheChange(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(notesPath)))
	if err != nil {
		t.Fatalf("RED: read %s: %v", notesPath, err)
	}
	var bullets []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, bulletPrefix) {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one line that starts with %q in %s, got %d", bulletPrefix, notesPath, len(bullets))
	}
	bullet := bullets[0]
	if !strings.Contains(bullet, adrNumber) {
		t.Fatalf("the bullet does not cite %s", adrNumber)
	}
	if match := noChangeVerdict.FindStringSubmatch(bullet); match != nil {
		reason := match[1]
		if words := len(strings.Fields(reason)); words < 5 {
			t.Errorf("the no-change reason has %d words, want at least 5: %q", words, reason)
		}
		if !reasonAnchor.MatchString(reason) {
			t.Errorf("the no-change reason names neither the setup link nor the prompt: %q", reason)
		}
		return
	}
	if len(personaName.FindAllString(bullet, -1)) == 0 {
		t.Fatalf("the bullet states neither %q nor a persona to change", "No persona changes under "+adrNumber+", because ...")
	}
	lower := strings.ToLower(bullet)
	for _, field := range proposalFields {
		if !strings.Contains(lower, field) {
			t.Errorf("a persona change is proposed but the bullet lacks %q (ADR-0133 fix text)", field)
		}
	}
}

func TestC2849_004_TheAgentsFilesMatchTheVerdictOfTheBullet(t *testing.T) {
	root := acsassert.RepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(notesPath)))
	if err != nil {
		t.Fatalf("RED: read %s: %v", notesPath, err)
	}
	var bullets []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, bulletPrefix) {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one line that starts with %q in %s, got %d", bulletPrefix, notesPath, len(bullets))
	}
	bullet := bullets[0]
	status, _, code, err := acsassert.SubprocessOutput("git", "-C", root, "status", "--porcelain", "--", "agents")
	if err != nil || code != 0 {
		t.Fatalf("git status exit=%d: %v", code, err)
	}
	var changed []string
	for _, line := range strings.Split(strings.TrimSpace(status), "\n") {
		if line != "" {
			changed = append(changed, strings.TrimSuffix(filepath.Base(strings.TrimSpace(line[2:])), ".md"))
		}
	}
	sort.Strings(changed)
	var want []string
	if !noChangeVerdict.MatchString(bullet) {
		seen := map[string]bool{}
		for _, name := range personaName.FindAllString(bullet, -1) {
			if !seen[name] {
				seen[name] = true
				want = append(want, name)
			}
		}
		sort.Strings(want)
	}
	if strings.Join(changed, ",") != strings.Join(want, ",") {
		t.Errorf("the agents/ files changed %v, the verdict of the bullet implies %v", changed, want)
	}
}

func TestC2849_005_TheNotesKeepEveryEarlierLineAddOneBulletStayUnderTheCeilingAndPassTheSentenceLint(t *testing.T) {
	root := acsassert.RepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(notesPath)))
	if err != nil {
		t.Fatalf("RED: read %s: %v", notesPath, err)
	}
	text := string(raw)
	var bulletCount int
	var current []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.HasPrefix(line, bulletPrefix) {
			bulletCount++
			continue
		}
		current = append(current, line)
	}
	if bulletCount != 1 {
		t.Fatalf("RED: want exactly one line that starts with %q in %s, got %d", bulletPrefix, notesPath, bulletCount)
	}
	head, _, code, err := acsassert.SubprocessOutput("git", "-C", root, "show", "HEAD:"+notesPath)
	if err != nil || code != 0 {
		t.Fatalf("git show HEAD:%s exit=%d: %v", notesPath, code, err)
	}
	var earlier []string
	for _, line := range strings.Split(strings.TrimRight(head, "\n"), "\n") {
		if !strings.HasPrefix(line, bulletPrefix) {
			earlier = append(earlier, line)
		}
	}
	if strings.Join(current, "\n") != strings.Join(earlier, "\n") {
		t.Errorf("the earlier lines of %s changed: %d lines now, %d at HEAD", notesPath, len(current), len(earlier))
	}
	if size := len(text); size >= notesByteCeil {
		t.Errorf("%s has %d bytes, the ceiling is %d", notesPath, size, notesByteCeil)
	}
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
