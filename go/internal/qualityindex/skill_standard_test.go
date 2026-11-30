package qualityindex

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

var criterionRow = regexp.MustCompile("^\\| `(G-[A-Za-z.<>0-9-]+)` \\|")

const certificateLine = "Certificate kinds: "

var exampleFence = regexp.MustCompile("(?s)```markdown (scores|plan)-example\n(.*?)```")

type skillCriterion struct {
	verifier, dimension string
	neverNA             bool
}

func readSkillFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "skills", "quality-index", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func standardRows(t *testing.T, text string) (ids []string, rows map[string]skillCriterion) {
	t.Helper()
	rows = map[string]skillCriterion{}
	for _, line := range strings.Split(text, "\n") {
		m := criterionRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) != 7 {
			t.Fatalf("criterion row %q has %d cells, want 5 columns", m[1], len(cells)-2)
		}
		cell := func(i int) string { return strings.Trim(strings.TrimSpace(cells[i]), "`") }
		ids = append(ids, m[1])
		rows[m[1]] = skillCriterion{verifier: cell(2), dimension: cell(4), neverNA: strings.HasPrefix(strings.TrimSpace(cells[5]), "never")}
	}
	return ids, rows
}

func certificateKindsLine(text string) []string {
	var kinds []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, certificateLine) {
			for _, m := range backticked.FindAllStringSubmatch(line, -1) {
				kinds = append(kinds, m[1])
			}
		}
	}
	return kinds
}

func TestTheSkillProjectsTheCriteriaItsCodeDefines(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"SKILL.md", "COMPACT.md"} {
		ids, rows := standardRows(t, readSkillFile(t, name))
		if !reflect.DeepEqual(ids, CriterionIDs()) {
			t.Errorf("%s criteria table lists %v, want %v in code order", name, ids, CriterionIDs())
		}
		for _, id := range CriterionIDs() {
			wantV, _ := CriterionVerifier(id)
			wantD, _ := CriterionDimension(id)
			want := skillCriterion{string(wantV), wantD, CriterionNeverNA(id)}
			if rows[id] != want {
				t.Errorf("%s row %s = %+v, want %+v", name, id, rows[id], want)
			}
		}
		if got := certificateKindsLine(readSkillFile(t, name)); !reflect.DeepEqual(got, CertificateKinds()) {
			t.Errorf("%s %q line lists %v, want %v", name, strings.TrimSpace(certificateLine), got, CertificateKinds())
		}
	}
}

func criterionLines(text string) map[string]string {
	lines := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if m := criterionRow.FindStringSubmatch(line); m != nil {
			lines[m[1]] = line
		}
	}
	return lines
}

func TestCompactCriterionRowsEqualTheSkillRowsCellForCell(t *testing.T) {
	t.Parallel()
	skill := criterionLines(readSkillFile(t, "SKILL.md"))
	compact := criterionLines(readSkillFile(t, "COMPACT.md"))
	for _, id := range CriterionIDs() {
		if skill[id] == "" || compact[id] != skill[id] {
			t.Errorf("COMPACT row %s = %q, want the SKILL row %q", id, compact[id], skill[id])
		}
	}
}

func TestBothFilesTeachTheCommandPrintsClause(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"SKILL.md", "COMPACT.md"} {
		if !strings.Contains(readSkillFile(t, name), "`prints \"<fragment>\"`") {
			t.Errorf("%s does not teach the optional prints clause of a command certificate", name)
		}
	}
}

func TestTheDimensionBarsCiteTheirCriteria(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"correctness":     {"G-ACCEPT"},
		"maintainability": {"G-COMMENT", "G-SIZE"},
	}
	for _, name := range []string{"SKILL.md", "COMPACT.md"} {
		for _, line := range strings.Split(readSkillFile(t, name), "\n") {
			m := tableKey.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			for _, cited := range want[m[1]] {
				if !strings.Contains(line, cited) {
					t.Errorf("%s: the %s bar does not cite %s", name, m[1], cited)
				}
			}
		}
	}
}

func TestTheSkillGivesEveryCriterionAndDimensionItsAnchors(t *testing.T) {
	t.Parallel()
	text := readSkillFile(t, "SKILL.md")
	for _, id := range CriterionIDs() {
		prefix := "- `" + id + "` PASS — "
		line := lineWithPrefix(text, prefix)
		if line == "" || !strings.Contains(line, "; FAIL — ") {
			t.Errorf("SKILL.md has no `%s PASS … ; FAIL …` anchor line for %s", prefix, id)
		}
	}
	for _, key := range Keys() {
		if lineWithPrefix(text, "- `"+key+"` 3 vs 4 — ") == "" {
			t.Errorf("SKILL.md has no 3-versus-4 anchor for dimension %s", key)
		}
	}
}

func lineWithPrefix(text, prefix string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func TestTheSkillExamplesParseWithTheRealReaders(t *testing.T) {
	t.Parallel()
	var scoreBlocks, planBlocks int
	for _, m := range exampleFence.FindAllStringSubmatch(readSkillFile(t, "SKILL.md"), -1) {
		switch m[1] {
		case "scores":
			scoreBlocks++
			scores, problems := ParseScores(m[2])
			if len(problems) != 0 {
				t.Errorf("scores example does not parse: %v", problems)
			}
			if p := CapFailedCriteria(scores, []string{"G-COMMENT"}); len(p) != 0 {
				t.Errorf("the scores example breaks the cap it teaches: %v", p)
			}
		case "plan":
			planBlocks++
			if _, problems := ParsePlan(m[2]); len(problems) != 0 {
				t.Errorf("plan example does not parse: %v", problems)
			}
		}
	}
	if scoreBlocks == 0 || planBlocks == 0 {
		t.Fatalf("SKILL.md carries %d scores examples and %d plan examples, want at least one of each", scoreBlocks, planBlocks)
	}
}
