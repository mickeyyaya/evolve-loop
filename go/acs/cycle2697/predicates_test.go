//go:build acs

package cycle2697

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const packageNote = "docs/architecture/packages/internal-incidentkb.md"

const planDoc = "docs/plans/incident-knowledge-base-2026-11.md"

var isoDate = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

func statedCutoffLines(text string) []int {
	var lines []int
	for i, line := range strings.Split(text, "\n") {
		for _, d := range isoDate.FindAllString(line, -1) {
			if d == incidentkb.LegacyCutoff {
				lines = append(lines, i+1)
				break
			}
		}
	}
	return lines
}

func readDoc(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), rel))
	if err != nil {
		t.Fatalf("RED: %s unreadable: %v", rel, err)
	}
	return string(b)
}

func TestC2697_001_PackageNoteStatesNoCutoffLiteral(t *testing.T) {
	if lines := statedCutoffLines(readDoc(t, packageNote)); len(lines) != 0 {
		t.Errorf("%s states incidentkb.LegacyCutoff %q as a literal on lines %v", packageNote, incidentkb.LegacyCutoff, lines)
	}
}

func TestC2697_002_PlanStatesNoCutoffLiteral(t *testing.T) {
	if lines := statedCutoffLines(readDoc(t, planDoc)); len(lines) != 0 {
		t.Errorf("%s states incidentkb.LegacyCutoff %q as a literal on lines %v", planDoc, incidentkb.LegacyCutoff, lines)
	}
}

func TestC2697_003_ScanFlagsTheLiteralAndIgnoresOtherDates(t *testing.T) {
	withCutoff := "a\nthe cutoff is " + incidentkb.LegacyCutoff + " today\n"
	otherDatesOnly := "records of 2026-11-19 to 2026-11-21 and 1999-01-01\n"
	if got := statedCutoffLines(withCutoff); len(got) != 1 || got[0] != 2 {
		t.Errorf("scan missed the cutoff literal: lines %v", got)
	}
	if got := statedCutoffLines(otherDatesOnly); len(got) != 0 {
		t.Errorf("scan flagged a date that is not the cutoff: lines %v", got)
	}
}

func TestC2697_004_DocsStillNameTheConstant(t *testing.T) {
	for _, rel := range []string{packageNote, planDoc} {
		if !strings.Contains(readDoc(t, rel), "LegacyCutoff") {
			t.Errorf("%s no longer names the constant LegacyCutoff", rel)
		}
	}
}

func TestC2697_005_ChangedDocsPassSteLintStrict(t *testing.T) {
	root := acsassert.RepoRoot(t)
	out, errOut, code, err := acsassert.SubprocessOutput("go", "-C", filepath.Join(root, "go"), "run", "./cmd/evolve",
		"docs", "ste-lint", "--strict", "--project-root", root, packageNote, planDoc)
	if err != nil {
		t.Fatalf("ste-lint did not run: %v", err)
	}
	if code != 0 || !strings.Contains(out, "ste-lint: 0 finding(s)") {
		t.Errorf("ste-lint rc=%d out=%q stderr=%q", code, out, errOut)
	}
}
