//go:build acs

package cycle2747

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var (
	refusalTests = []string{
		"TestRunLand_AUnionMergeThatKeepsALineThePatchRemovesIsRefusedNamingTheFile",
		"TestRunLand_ASalvageLeafWithAUnionKeptStaleLineIsRefusedNamingTheFile",
	}
	passTests = []string{
		"TestRunLand_ARebuildThatEqualsThePatchPassesWithNoRefusal",
		"TestRunLand_AUnionAppendOnAnAppendOnlyListIsNotRefused",
	}
	unionRules = []string{"CHANGELOG.md", "go/.apicover-enforce"}
)

func runLandTests(t *testing.T, names []string) {
	t.Helper()
	modDir := acsassert.GoModuleDir(t)
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, _, code, err := acsassert.SubprocessOutputIn(modDir, "go", "test", "-count=1", "-v", "-run", pattern, "./cmd/evolve")
	if code < 0 {
		t.Fatalf("go test did not run: %v", err)
	}
	var missing []string
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("did not pass (exit %d): %s\n%s", code, strings.Join(missing, ", "), acsassert.OutputTail(out, 25))
	}
}

func TestC2747_001_AUnionKeptStaleLineIsRefusedNamingTheFileOnBothLandPaths(t *testing.T) {
	runLandTests(t, refusalTests)
}

func TestC2747_002_ARebuildEqualToItsPatchPassesAndAUnionAppendIsNotRefused(t *testing.T) {
	runLandTests(t, passTests)
}

func ruleReason(lines []string, path string) (rule string, reason string, found bool) {
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != path || !containsField(fields[1:], "merge=union") {
			continue
		}
		var block []string
		for j := i - 1; j >= 0; j-- {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" {
				break
			}
			if strings.HasPrefix(trimmed, "#") {
				block = append([]string{strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))}, block...)
				continue
			}
			if len(block) > 0 {
				break
			}
		}
		return line, strings.Join(block, " "), true
	}
	return "", "", false
}

func containsField(fields []string, want string) bool {
	for _, f := range fields {
		if f == want {
			return true
		}
	}
	return false
}

// acs-predicate: config-check
func TestC2747_003_EveryHubUnionRuleIsNamedWithItsReasonInTheTrackedGitattributes(t *testing.T) {
	root := acsassert.RepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".gitattributes"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--error-unmatch", ".gitattributes"); code != 0 {
		t.Errorf(".gitattributes is untracked: a reviewer of a diff cannot see it")
	}
	lines := strings.Split(string(raw), "\n")
	for _, path := range unionRules {
		_, reason, found := ruleReason(lines, path)
		if !found {
			t.Errorf("RED: .gitattributes has no `%s merge=union` rule; name the rule with its reason", path)
			continue
		}
		if len(strings.Fields(reason)) < 6 {
			t.Errorf("RED: the rule for %s has no reason in the comment block above it (got %q)", path, reason)
		}
		out, _, code, err := acsassert.SubprocessOutput("git", "-C", root, "check-attr", "merge", "--", path)
		if err != nil || code != 0 || !strings.HasSuffix(strings.TrimSpace(out), ": merge: union") {
			t.Errorf("git does not apply merge=union to %s: %q (exit %d, err %v)", path, out, code, err)
		}
	}
}
