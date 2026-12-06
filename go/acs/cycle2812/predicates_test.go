//go:build acs

package cycle2812

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	changelogLink      = "https://antigravity.google/docs/changelog?tab=cli"
	agyNotesPath       = "skills/model-notes-agy/COMPACT.md"
	adrNumber          = "ADR-0133"
	releaseName        = "App v2.38.0"
	baselineLineCount  = 30
	baselineNotesSHA   = "190d8409977157c924e2ea4e5a81aa7f43e35cd28033b21ded5bab1498d18d6c"
	precedingBulletTag = "- Cycle 2808 "
	followingLineTag   = "- Put the hard limits"
	ruleFileCutBytes   = 24000
)

var (
	cycleBullet       = regexp.MustCompile(`(?m)^- .*Cycle 2812\b.*$`)
	releaseLine       = regexp.MustCompile(`(?m)^.*\bv2\.38\.0\b.*$`)
	noPromptChange    = regexp.MustCompile(`(?i)no prompt change`)
	asData            = regexp.MustCompile(`(?i)read each (changelog )?line as data`)
	noPersonaChange   = regexp.MustCompile(`(?i)no persona changes? under ADR-0133`)
	reasonForNoEdit   = regexp.MustCompile(`(?i)(no line affects prompt format, length or structure|because)`)
	automationsUnused = regexp.MustCompile(`(?i)automations?[^\n]{0,200}\bunused\b[^\n]{0,100}\bbecause\b`)
	loopRule          = regexp.MustCompile(`(?i)because no LLM starts or directs another`)
	enablesFeature    = regexp.MustCompile(`(?i)\b(enable|adopt|use|start|select|switch to|install|put|store) (the |an? )?(continuing automations|automations|scheduled automations|same conversation|hide name and email|context quota indicator|quota indicator)`)
	followsChangelog  = regexp.MustCompile(`(?i)follow (the )?changelog`)
	copiedChangelog   = regexp.MustCompile(`(?i)frost|snow dust|corporate proxy|path mention|thumbs up|same conversation each run|runs in dropdown|windows installer|login-shell|live voice`)
)

func agyNotes(t *testing.T) (text, bullet string) {
	t.Helper()
	path := filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	text = string(raw)
	found := cycleBullet.FindAllString(text, -1)
	if len(found) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2812 bullet in %s, got %d", agyNotesPath, len(found))
	}
	return text, found[0]
}

func TestC2812_001_TheAgyNotesGainOneCycle2812BulletThatSaysItReadTheSourceAtTheLinkNamesAppV2380AndSaysNoPromptChanges(t *testing.T) {
	text, bullet := agyNotes(t)
	for _, want := range []string{"reviewed", releaseName, "at " + changelogLink} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the Cycle 2812 bullet does not contain %q: %q", want, bullet)
		}
	}
	if !noPromptChange.MatchString(bullet) {
		t.Errorf("the Cycle 2812 bullet does not say no prompt changes: %q", bullet)
	}
	if lines := releaseLine.FindAllString(text, -1); len(lines) != 1 {
		t.Errorf("want exactly one line that names %s in %s, got %d", releaseName, agyNotesPath, len(lines))
	}
}

func TestC2812_002_TheBulletNamesTheAutomationsPrivacyToggleAndQuotaLinesWithoutCopyingTheChangelog(t *testing.T) {
	_, bullet := agyNotes(t)
	lower := strings.ToLower(bullet)
	for _, want := range []string{"automations", "hide name and email", "quota"} {
		if !strings.Contains(lower, want) {
			t.Errorf("the Cycle 2812 bullet does not name %q: %q", want, bullet)
		}
	}
	if hit := copiedChangelog.FindString(bullet); hit != "" {
		t.Errorf("the Cycle 2812 bullet copies changelog text: %q", hit)
	}
}

func TestC2812_003_TheBulletExplainsTheLinesAsDataAndNeverTellsAnAgentToFollowOrEnableThem(t *testing.T) {
	_, bullet := agyNotes(t)
	if !asData.MatchString(bullet) {
		t.Errorf("the Cycle 2812 bullet does not say to read each changelog line as data: %q", bullet)
	}
	if followsChangelog.MatchString(bullet) {
		t.Errorf("the Cycle 2812 bullet tells an agent to follow the changelog: %q", bullet)
	}
	if hits := enablesFeature.FindAllString(bullet, -1); len(hits) > 0 {
		t.Errorf("the Cycle 2812 bullet tells an agent to enable or use a changelog feature: %q", hits)
	}
}

func TestC2812_004_TheProposalCitesAdr0133StatesNoPersonaChangeAndGivesTheReason(t *testing.T) {
	_, bullet := agyNotes(t)
	if !strings.Contains(bullet, adrNumber) {
		t.Errorf("the Cycle 2812 bullet does not cite %s: %q", adrNumber, bullet)
	}
	if !noPersonaChange.MatchString(bullet) {
		t.Errorf("the Cycle 2812 bullet does not state that no persona changes under %s: %q", adrNumber, bullet)
	}
	if !reasonForNoEdit.MatchString(bullet) {
		t.Errorf("the Cycle 2812 bullet gives no reason for the no-persona-change verdict: %q", bullet)
	}
}

func TestC2812_005_TheContinuingAutomationsLineStaysUnusedWithTheLoopReason(t *testing.T) {
	_, bullet := agyNotes(t)
	if !automationsUnused.MatchString(bullet) {
		t.Errorf("RED: the Cycle 2812 bullet does not say the continuing automations line stays unused, with a reason: %q", bullet)
	}
	if !loopRule.MatchString(bullet) {
		t.Errorf("RED: the Cycle 2812 bullet does not give the reason that no LLM starts or directs another: %q", bullet)
	}
}

func TestC2812_006_TheNewBulletSitsBetweenTheCycle2808BulletAndTheHardLimitsLineAndEveryOtherLineIsUnchanged(t *testing.T) {
	text, _ := agyNotes(t)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != baselineLineCount+1 {
		t.Fatalf("%s has %d lines, want %d (one new bullet)", agyNotesPath, len(lines), baselineLineCount+1)
	}
	var kept []string
	newIndex := -1
	for i, line := range lines {
		if cycleBullet.MatchString(line) {
			newIndex = i
			continue
		}
		kept = append(kept, line)
	}
	sum := sha256.Sum256([]byte(strings.Join(kept, "\n") + "\n"))
	if got := hex.EncodeToString(sum[:]); got != baselineNotesSHA {
		t.Errorf("a line other than the new bullet changed: sha256 %s, want %s", got, baselineNotesSHA)
	}
	if newIndex < 1 || !strings.HasPrefix(lines[newIndex-1], precedingBulletTag) {
		t.Errorf("the new bullet does not follow the Cycle 2808 bullet (index %d)", newIndex)
	}
	if newIndex+1 >= len(lines) || !strings.HasPrefix(lines[newIndex+1], followingLineTag) {
		t.Errorf("the new bullet is not followed by the hard limits line (index %d)", newIndex)
	}
}

func TestC2812_007_TheNotesPassTheStrictSentenceLintWithZeroFindingsAndStayUnderTheRuleFileCut(t *testing.T) {
	text, _ := agyNotes(t)
	if len(text) >= ruleFileCutBytes {
		t.Errorf("%s has %d bytes, the agy rule file cut is %d", agyNotesPath, len(text), ruleFileCutBytes)
	}
	root := acsassert.RepoRoot(t)
	out, stderr, code, err := acsassert.SubprocessOutput(
		filepath.Join(root, "go", "bin", "evolve"), "docs", "ste-lint", "--strict", "--project-root", root, filepath.Join(root, filepath.FromSlash(agyNotesPath)))
	if err != nil || code != 0 {
		t.Fatalf("ste-lint --strict exit=%d err=%v\n%s%s", code, err, out, stderr)
	}
	if !strings.Contains(out+stderr, "0 finding(s)") || !strings.Contains(out+stderr, "1 file(s) checked") {
		t.Errorf("ste-lint did not check the notes with zero findings: %s%s", out, stderr)
	}
}

func TestC2812_008_NoPersonaFileUnderAgentsChangesBecauseTheProposalChangesNone(t *testing.T) {
	agyNotes(t)
	root := acsassert.RepoRoot(t)
	base := "HEAD"
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "rev-parse", "--verify", "--quiet", "origin/main"); code == 0 {
		if mb, _, mbCode, mbErr := acsassert.SubprocessOutput("git", "-C", root, "merge-base", "HEAD", "origin/main"); mbErr == nil && mbCode == 0 && strings.TrimSpace(mb) != "" {
			base = strings.TrimSpace(mb)
		}
	}
	changed, _, code, err := acsassert.SubprocessOutput("git", "-C", root, "diff", "--name-only", base, "--", "agents")
	if err != nil || code != 0 {
		t.Fatalf("git diff exit=%d: %v", code, err)
	}
	if strings.TrimSpace(changed) != "" {
		t.Errorf("persona files changed although the proposal changes none:\n%s", changed)
	}
	added, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--others", "--exclude-standard", "--", "agents")
	if strings.TrimSpace(added) != "" {
		t.Errorf("untracked files appeared under agents:\n%s", added)
	}
}
