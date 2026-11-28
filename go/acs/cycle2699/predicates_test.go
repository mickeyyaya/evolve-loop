//go:build acs

package cycle2699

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
	baselineLineCount  = 27
	baselineNotesSHA   = "eb6377ef0a40704d371f1078187b16031549e54503865c050e001a36816bdb66"
	precedingBulletTag = "- Cycle 2525 "
	followingLineTag   = "- Put the hard limits"
	noLLMDirectsOther  = "no llm starts or directs another"
)

var (
	cycleBullet      = regexp.MustCompile(`(?m)^- .*Cycle 2699\b.*$`)
	noPromptChange   = regexp.MustCompile(`(?i)no prompt change`)
	asData           = regexp.MustCompile(`(?i)read each (changelog )?line as data`)
	noPersonaChange  = regexp.MustCompile(`(?i)no persona changes? under ADR-0133`)
	reasonForNoEdit  = regexp.MustCompile(`(?i)(no line affects prompt format, length or structure|because)`)
	apiUnused        = regexp.MustCompile(`(?i)conversation management api[^.\n]{0,80}stays unused[^.\n]{0,40}because`)
	enablesFeature   = regexp.MustCompile(`(?i)\b(enable|adopt|use|start|select|switch to) (the |an? )?(conversation management api|conversations skill|auto permission mode|auto-resume|conversation resume)\b`)
	followsChangelog = regexp.MustCompile(`(?i)follow (the )?changelog`)
	copiedChangelog  = regexp.MustCompile(`(?i)automatic resumption on startup|diagnostic uploads|compressed diagnostic|plugin panel links|unlimited by default|pruning older conversations|clickup|midpage|descrybe|rtl text direction|swarm board|on-demand message paging|sensitive configuration directories|match highlighting`)
)

func notesLines(t *testing.T) []string {
	t.Helper()
	notesFile := filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath))
	if !acsassert.FileExists(t, notesFile) {
		t.Fatalf("RED: %s is not readable", agyNotesPath)
	}
	raw, err := os.ReadFile(notesFile)
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

func cycleLine(t *testing.T) string {
	t.Helper()
	var bullets []string
	for _, line := range notesLines(t) {
		if cycleBullet.MatchString(line) {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2699 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	return bullets[0]
}

func TestC2699_001_TheAgyNotesGainOneCycle2699BulletThatNamesTheSourceLinkAndTheReleasesAndSaysNoPromptChanges(t *testing.T) {
	bullet := cycleLine(t)
	for _, want := range []string{"reviewed", changelogLink, "2.35.1", "2.35.0", "1.5.13", "1.5.16"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the Cycle 2699 bullet does not contain %q: %q", want, bullet)
		}
	}
	if !noPromptChange.MatchString(bullet) {
		t.Errorf("the Cycle 2699 bullet does not say no prompt changes: %q", bullet)
	}
}

func TestC2699_002_TheBulletNamesTheResumeConversationApiSearchAndPermissionLinesWithoutCopyingTheChangelog(t *testing.T) {
	bullet := cycleLine(t)
	lower := strings.ToLower(bullet)
	for _, want := range []string{"conversation resume", "conversation management api", "artifact search", "permission mode"} {
		if !strings.Contains(lower, want) {
			t.Errorf("the Cycle 2699 bullet does not name %q: %q", want, bullet)
		}
	}
	if hit := copiedChangelog.FindString(bullet); hit != "" {
		t.Errorf("the Cycle 2699 bullet copies changelog text: %q", hit)
	}
}

func TestC2699_003_TheBulletExplainsTheLinesAsDataAndNeverTellsAnAgentToFollowOrEnableThem(t *testing.T) {
	bullet := cycleLine(t)
	if !asData.MatchString(bullet) {
		t.Errorf("the Cycle 2699 bullet does not say to read each changelog line as data: %q", bullet)
	}
	if followsChangelog.MatchString(bullet) {
		t.Errorf("the Cycle 2699 bullet tells an agent to follow the changelog: %q", bullet)
	}
	if hits := enablesFeature.FindAllString(bullet, -1); len(hits) > 0 {
		t.Errorf("the Cycle 2699 bullet tells an agent to enable or use a changelog feature: %q", hits)
	}
}

func TestC2699_004_TheProposalCitesAdr0133StatesNoPersonaChangeAndGivesTheReason(t *testing.T) {
	bullet := cycleLine(t)
	if !strings.Contains(bullet, adrNumber) {
		t.Errorf("the Cycle 2699 bullet does not cite %s: %q", adrNumber, bullet)
	}
	if !noPersonaChange.MatchString(bullet) {
		t.Errorf("the Cycle 2699 bullet does not state that no persona changes under %s: %q", adrNumber, bullet)
	}
	if !reasonForNoEdit.MatchString(bullet) {
		t.Errorf("the Cycle 2699 bullet gives no reason for the no-persona-change verdict: %q", bullet)
	}
}

func TestC2699_005_TheConversationManagementApiStaysUnusedWithAReasonThatTiesToTheNoLLMRule(t *testing.T) {
	bullet := cycleLine(t)
	if !apiUnused.MatchString(bullet) {
		t.Errorf("RED: the Cycle 2699 bullet does not say the Conversation Management API stays unused, with a reason: %q", bullet)
	}
	if !strings.Contains(strings.ToLower(bullet), noLLMDirectsOther) {
		t.Errorf("the Cycle 2699 bullet does not tie the verdict to the rule %q: %q", noLLMDirectsOther, bullet)
	}
}

func TestC2699_006_TheNewBulletSitsBetweenTheCycle2525BulletAndTheHardLimitsLineAndEveryOtherLineIsUnchanged(t *testing.T) {
	cycleLine(t)
	lines := notesLines(t)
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
		t.Errorf("the new bullet does not follow the Cycle 2525 bullet (index %d)", newIndex)
	}
	if newIndex+1 >= len(lines) || !strings.HasPrefix(lines[newIndex+1], followingLineTag) {
		t.Errorf("the new bullet is not followed by the hard limits line (index %d)", newIndex)
	}
}

func TestC2699_007_TheNotesPassTheStrictSentenceLintWithZeroFindings(t *testing.T) {
	cycleLine(t)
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

func TestC2699_008_NoPersonaFileUnderAgentsChangesBecauseTheProposalChangesNone(t *testing.T) {
	cycleLine(t)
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
