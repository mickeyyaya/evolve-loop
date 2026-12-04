//go:build acs

package cycle2783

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
	baselineLineCount  = 28
	baselineNotesSHA   = "ed89e38da2616a8c8f7b46d85887cacd367c1bc25b3514242a2dc25e019b8170"
	precedingBulletTag = "- Cycle 2699 "
	followingLineTag   = "- Put the hard limits"
)

var (
	cycleBullet      = regexp.MustCompile(`(?m)^- .*Cycle 2783\b.*$`)
	noPromptChange   = regexp.MustCompile(`(?i)no prompt change`)
	asData           = regexp.MustCompile(`(?i)read each (changelog )?line as data`)
	noPersonaChange  = regexp.MustCompile(`(?i)no persona changes? under ADR-0133`)
	reasonForNoEdit  = regexp.MustCompile(`(?i)(no line affects prompt format, length or structure|because)`)
	skillsPathUnused = regexp.MustCompile(`(?i)agents/skills[^.\n]{0,120}stays unused[^.\n]{0,80}because`)
	enablesFeature   = regexp.MustCompile(`(?i)\b(enable|adopt|use|start|select|switch to|install|put|store) (the |an? )?(floating composer|auto mode|voice context|custom skills|skills (in|from|under) ~?/?\.agents)`)
	followsChangelog = regexp.MustCompile(`(?i)follow (the )?changelog`)
	copiedChangelog  = regexp.MustCompile(`(?i)dashed circle|option\+cmd|offline access|see more|prepaid wallet|refresh tokens|grayed-out|file and zoom|latex|unread replies|saved drafts|13 improvements|26 fixes|microphone`)
)

func TestC2783_001_TheAgyNotesGainOneCycle2783BulletThatSaysItReadTheSourceAtTheLinkNamesTheReleasesAndSaysNoPromptChanges(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	bullet := bullets[0]
	for _, want := range []string{"reviewed", "at " + changelogLink, "2.36.0", "2.35.2"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the Cycle 2783 bullet does not contain %q: %q", want, bullet)
		}
	}
	if !noPromptChange.MatchString(bullet) {
		t.Errorf("the Cycle 2783 bullet does not say no prompt changes: %q", bullet)
	}
}

func TestC2783_002_TheBulletNamesTheComposerAutoModeVoiceAndSkillsPathLinesWithoutCopyingTheChangelog(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	bullet := bullets[0]
	lower := strings.ToLower(bullet)
	for _, want := range []string{"floating composer", "auto mode", "voice", "agents/skills"} {
		if !strings.Contains(lower, want) {
			t.Errorf("the Cycle 2783 bullet does not name %q: %q", want, bullet)
		}
	}
	if hit := copiedChangelog.FindString(bullet); hit != "" {
		t.Errorf("the Cycle 2783 bullet copies changelog text: %q", hit)
	}
}

func TestC2783_003_TheBulletExplainsTheLinesAsDataAndNeverTellsAnAgentToFollowOrEnableThem(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	bullet := bullets[0]
	if !asData.MatchString(bullet) {
		t.Errorf("the Cycle 2783 bullet does not say to read each changelog line as data: %q", bullet)
	}
	if followsChangelog.MatchString(bullet) {
		t.Errorf("the Cycle 2783 bullet tells an agent to follow the changelog: %q", bullet)
	}
	if hits := enablesFeature.FindAllString(bullet, -1); len(hits) > 0 {
		t.Errorf("the Cycle 2783 bullet tells an agent to enable or use a changelog feature: %q", hits)
	}
}

func TestC2783_004_TheProposalCitesAdr0133StatesNoPersonaChangeAndGivesTheReason(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	bullet := bullets[0]
	if !strings.Contains(bullet, adrNumber) {
		t.Errorf("the Cycle 2783 bullet does not cite %s: %q", adrNumber, bullet)
	}
	if !noPersonaChange.MatchString(bullet) {
		t.Errorf("the Cycle 2783 bullet does not state that no persona changes under %s: %q", adrNumber, bullet)
	}
	if !reasonForNoEdit.MatchString(bullet) {
		t.Errorf("the Cycle 2783 bullet gives no reason for the no-persona-change verdict: %q", bullet)
	}
}

func TestC2783_005_TheCustomSkillsPathStaysUnusedWithAReason(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	bullet := bullets[0]
	if !skillsPathUnused.MatchString(bullet) {
		t.Errorf("RED: the Cycle 2783 bullet does not say the ~/.agents/skills discovery stays unused, with a reason: %q", bullet)
	}
}

func TestC2783_006_TheNewBulletSitsBetweenTheCycle2699BulletAndTheHardLimitsLineAndEveryOtherLineIsUnchanged(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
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
		t.Errorf("the new bullet does not follow the Cycle 2699 bullet (index %d)", newIndex)
	}
	if newIndex+1 >= len(lines) || !strings.HasPrefix(lines[newIndex+1], followingLineTag) {
		t.Errorf("the new bullet is not followed by the hard limits line (index %d)", newIndex)
	}
}

func TestC2783_007_TheNotesPassTheStrictSentenceLintWithZeroFindings(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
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

func TestC2783_008_NoPersonaFileUnderAgentsChangesBecauseTheProposalChangesNone(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	bullets := cycleBullet.FindAllString(string(raw), -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2783 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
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
