//go:build acs

package cycle2855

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
	releaseName        = "1.5.26"
	baselineLineCount  = 34
	baselineNotesSHA   = "f72127a84f9ebc6e3d2fb975be8aa63805541e42cba2b51589c3f4b711084a8a"
	precedingBulletTag = "- Cycle 2853 "
	followingLineTag   = "- Put the hard limits"
	ruleFileCutBytes   = 24000
)

var (
	cycleBullet      = regexp.MustCompile(`(?m)^- .*Cycle 2855\b.*$`)
	releaseLine      = regexp.MustCompile(`(?m)^.*\b1\.5\.26\b.*$`)
	noPromptChange   = regexp.MustCompile(`(?i)no prompt change`)
	asData           = regexp.MustCompile(`(?i)read each (changelog )?line as data`)
	noPersonaChange  = regexp.MustCompile(`(?i)no persona changes? under ADR-0133`)
	reasonForNoEdit  = regexp.MustCompile(`(?i)(no line affects prompt format, length or structure|because)`)
	remoteUnused     = regexp.MustCompile(`(?i)remote-agent[^\n]{0,200}\bunused\b[^\n]{0,100}\bbecause\b`)
	mcpUnused        = regexp.MustCompile(`(?i)\bMCP\b[^\n]{0,200}\bunused\b[^\n]{0,100}\bbecause\b`)
	enablesFeature   = regexp.MustCompile(`(?i)\b(enable|adopt|use|start|select|switch to|install|put|store|opt in to) (the |an? )?(/credentials|/creds|--remote-agent|remote-agent|remote agent|http mcp|mcp over http|lazy mcp|run_workflow|remote control)`)
	followsChangelog = regexp.MustCompile(`(?i)follow (the )?changelog`)
	copiedChangelog  = regexp.MustCompile(`call_mcp_tool|eagerMcpServers|forceAllToolsEager|alwaysLoad|proceed-in-sandbox|transcript_full|Content-Length|Show all|mcpCapabilities|process-per-session|conversation_id|masked interactive panel|machine switcher`)
)

func notesAndBullet(t *testing.T) (string, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), filepath.FromSlash(agyNotesPath)))
	if err != nil {
		t.Fatalf("RED: %s is not readable: %v", agyNotesPath, err)
	}
	text := string(raw)
	bullets := cycleBullet.FindAllString(text, -1)
	if len(bullets) != 1 {
		t.Fatalf("RED: want exactly one Cycle 2855 bullet in %s, got %d", agyNotesPath, len(bullets))
	}
	return text, bullets[0]
}

func newBullet(t *testing.T) string {
	t.Helper()
	_, bullet := notesAndBullet(t)
	return bullet
}

func TestC2855_001_TheAgyNotesGainOneCycle2855BulletThatSaysItReadTheSourceAtTheLinkNamesRelease1526AndSaysNoPromptChanges(t *testing.T) {
	text, bullet := notesAndBullet(t)
	for _, want := range []string{"reviewed", "agy " + releaseName, "`agy changelog`", "at " + changelogLink} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the Cycle 2855 bullet does not contain %q: %q", want, bullet)
		}
	}
	if !noPromptChange.MatchString(bullet) {
		t.Errorf("the Cycle 2855 bullet does not say no prompt changes: %q", bullet)
	}
	if lines := releaseLine.FindAllString(text, -1); len(lines) != 1 {
		t.Errorf("want exactly one line that names %s in %s, got %d", releaseName, agyNotesPath, len(lines))
	}
}

func TestC2855_002_TheBulletNamesTheRemoteAgentAndMcpLinesWithoutCopyingTheChangelog(t *testing.T) {
	bullet := newBullet(t)
	lower := strings.ToLower(bullet)
	for _, want := range []string{"remote-agent", "mcp"} {
		if !strings.Contains(lower, want) {
			t.Errorf("the Cycle 2855 bullet does not name %q: %q", want, bullet)
		}
	}
	if hit := copiedChangelog.FindString(bullet); hit != "" {
		t.Errorf("the Cycle 2855 bullet copies changelog text: %q", hit)
	}
}

func TestC2855_003_TheBulletExplainsTheLinesAsDataAndNeverTellsAnAgentToFollowOrEnableThem(t *testing.T) {
	bullet := newBullet(t)
	if !asData.MatchString(bullet) {
		t.Errorf("the Cycle 2855 bullet does not say to read each changelog line as data: %q", bullet)
	}
	if followsChangelog.MatchString(bullet) {
		t.Errorf("the Cycle 2855 bullet tells an agent to follow the changelog: %q", bullet)
	}
	if hits := enablesFeature.FindAllString(bullet, -1); len(hits) > 0 {
		t.Errorf("the Cycle 2855 bullet tells an agent to enable or use a changelog feature: %q", hits)
	}
}

func TestC2855_004_TheProposalCitesAdr0133StatesNoPersonaChangeAndGivesTheReason(t *testing.T) {
	bullet := newBullet(t)
	if !strings.Contains(bullet, adrNumber) {
		t.Errorf("the Cycle 2855 bullet does not cite %s: %q", adrNumber, bullet)
	}
	if !noPersonaChange.MatchString(bullet) {
		t.Errorf("the Cycle 2855 bullet does not state that no persona changes under %s: %q", adrNumber, bullet)
	}
	if !reasonForNoEdit.MatchString(bullet) {
		t.Errorf("the Cycle 2855 bullet gives no reason for the no-persona-change verdict: %q", bullet)
	}
}

func TestC2855_005_TheRemoteAgentAndMcpLinesStayUnusedEachWithAReason(t *testing.T) {
	bullet := newBullet(t)
	if !remoteUnused.MatchString(bullet) {
		t.Errorf("RED: the Cycle 2855 bullet does not say the remote-agent lines stay unused, with a reason: %q", bullet)
	}
	if !mcpUnused.MatchString(bullet) {
		t.Errorf("RED: the Cycle 2855 bullet does not say the MCP lines stay unused, with a reason: %q", bullet)
	}
}

func TestC2855_006_TheNewBulletSitsBetweenTheCycle2853BulletAndTheHardLimitsLineAndEveryOtherLineIsUnchanged(t *testing.T) {
	text, _ := notesAndBullet(t)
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
		t.Errorf("the new bullet does not follow the Cycle 2853 bullet (index %d)", newIndex)
	}
	if newIndex+1 >= len(lines) || !strings.HasPrefix(lines[newIndex+1], followingLineTag) {
		t.Errorf("the new bullet is not followed by the hard limits line (index %d)", newIndex)
	}
}

func TestC2855_007_TheNotesPassTheStrictSentenceLintWithZeroFindingsAndStayUnderTheRuleFileCut(t *testing.T) {
	text, _ := notesAndBullet(t)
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

func TestC2855_008_NoPersonaFileUnderAgentsChangesBecauseTheProposalChangesNone(t *testing.T) {
	newBullet(t)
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
