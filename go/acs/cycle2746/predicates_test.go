//go:build acs

package cycle2746

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const hopRuleSlug = "the-audited-change-carries-over-up-to-three-moved-mains"

var adrFileName = regexp.MustCompile(`^(\d{4})-(.+)\.md$`)

func adrDir(root string) string { return filepath.Join(root, "docs", "architecture", "adr") }

func isPublishedBuildExplanation(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && strings.HasPrefix(filepath.ToSlash(rel), "docs/explain/builds/cycle-")
}

func hopRuleFile(t *testing.T, root string) (name, number string) {
	t.Helper()
	entries, err := os.ReadDir(adrDir(root))
	if err != nil {
		t.Fatalf("read adr dir: %v", err)
	}
	var found []string
	for _, e := range entries {
		if m := adrFileName.FindStringSubmatch(e.Name()); m != nil && m[2] == hopRuleSlug {
			found = append(found, e.Name())
		}
	}
	if len(found) != 1 {
		t.Fatalf("the hop-rule ADR names %d files %v; want exactly one", len(found), found)
	}
	return found[0], adrFileName.FindStringSubmatch(found[0])[1]
}

// acs-predicate: config-check
func TestC2746_001_EachADRNumberNamesExactlyOneFile(t *testing.T) {
	root := acsassert.RepoRoot(t)
	entries, err := os.ReadDir(adrDir(root))
	if err != nil {
		t.Fatalf("read adr dir: %v", err)
	}
	byNumber := map[string][]string{}
	for _, e := range entries {
		if m := adrFileName.FindStringSubmatch(e.Name()); m != nil {
			byNumber[m[1]] = append(byNumber[m[1]], e.Name())
		}
	}
	var shared []string
	for number, files := range byNumber {
		if len(files) > 1 {
			shared = append(shared, number+" "+strings.Join(files, ", "))
		}
	}
	sort.Strings(shared)
	for _, s := range shared {
		t.Errorf("RED: ADR number shared by several files: %s", s)
	}
}

func TestC2746_002_TheCIRunTestFailsOnTheCurrentTreeAndPassesOnceUnique(t *testing.T) {
	root := acsassert.RepoRoot(t)
	rel := "go/internal/docsfloor/adr_numbers_test.go"
	src, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatalf("RED: the CI-run test %s is missing: %v", rel, err)
	}
	if strings.Contains(string(src), "//go:build") {
		t.Errorf("RED: %s carries a build constraint, so `go test ./...` in CI skips it", rel)
	}
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--error-unmatch", rel); code != 0 {
		t.Errorf("RED: %s is untracked and would be dropped at ship", rel)
	}
	out, _, code, _ := acsassert.SubprocessOutput("go", "-C", filepath.Join(root, "go"),
		"test", "-count=1", "-v", "-run", "^TestADRNumbersAreUnique_", "./internal/docsfloor")
	if code < 0 || out == "" {
		t.Fatalf("RED: the go test run produced no output (exit %d)", code)
	}
	for _, name := range []string{
		"TestADRNumbersAreUnique_FixtureWithSharedNumberIsDetected",
		"TestADRNumbersAreUnique_FixtureWithDistinctNumbersIsClean",
		"TestADRNumbersAreUnique_EachNumberOnMainNamesOneFile",
	} {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not pass (exit %d)", name, code)
		}
	}
	if code != 0 {
		t.Errorf("RED: the CI test run exits %d", code)
	}
}

func TestC2746_003_EveryReferenceToTheRenumberedADRResolves(t *testing.T) {
	root := acsassert.RepoRoot(t)
	name, number := hopRuleFile(t, root)
	if number == "0172" {
		t.Fatalf("RED: the hop-rule ADR still carries number 0172 (%s)", name)
	}
	head, err := os.ReadFile(filepath.Join(adrDir(root), name))
	if err != nil {
		t.Fatal(err)
	}
	if first := strings.SplitN(string(head), "\n", 2)[0]; !strings.HasPrefix(first, "# ADR-"+number+":") {
		t.Errorf("RED: title %q does not carry ADR-%s", first, number)
	}
	oldPath := "0172-" + hopRuleSlug + ".md"
	for _, top := range []string{"docs", "go", ".evolve/evals"} {
		_ = filepath.WalkDir(filepath.Join(root, top), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !(strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".go")) {
				return nil
			}
			if strings.HasSuffix(p, filepath.Join("cycle2746", "predicates_test.go")) || isPublishedBuildExplanation(root, p) {
				return nil
			}
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return nil
			}
			if strings.Contains(string(raw), oldPath) {
				t.Errorf("RED: %s still points at the old path %s", p, oldPath)
			}
			return nil
		})
	}
	for _, rel := range []string{
		"docs/architecture/packages/internal-core.md",
		"docs/architecture/packages/internal-phases-ship.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		heading := regexp.MustCompile(`(?m)^## The hop rule of [^\n]*\(ADR-(\d{4})\)`).FindStringSubmatch(string(raw))
		if heading == nil {
			t.Errorf("RED: %s has no hop-rule heading citing an ADR number", rel)
		} else if heading[1] != number {
			t.Errorf("RED: %s cites ADR-%s, want ADR-%s", rel, heading[1], number)
		}
	}
}

func TestC2746_004_TheOtherADR0172AndItsLinksStayPut(t *testing.T) {
	root := acsassert.RepoRoot(t)
	kept := "0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md"
	if !acsassert.FileExists(t, filepath.Join(adrDir(root), kept)) {
		t.Fatalf("RED: %s must keep number 0172", kept)
	}
	for _, rel := range []string{
		"docs/architecture/adr/0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md",
		"docs/architecture/adr/0175-every-issue-goes-through-one-deterministic-evidence-process-and-its-record-matches-the-true-history.md",
		"docs/architecture/deliverable-verification.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), kept) {
			t.Errorf("RED: %s lost its link to %s", rel, kept)
		}
	}
}
