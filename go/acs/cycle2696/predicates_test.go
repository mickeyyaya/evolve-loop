//go:build acs

// Package cycle2696 encodes the acceptance of the cli-conformance-plan task.
package cycle2696

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	planRel    = "docs/plans/cli-conformance-2026-11.md"
	policyRel  = "docs/conventions/cli-design.md"
	parentItem = "cli-conformance-plan"
)

var (
	componentRef = regexp.MustCompile(`^CC-\d+$`)
	relLink      = regexp.MustCompile(`\]\(([^)#\s]+)(?:#[^)\s]*)?\)`)
)

type inboxItem struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Fix           string   `json:"fix"`
	Kind          string   `json:"kind"`
	PriorityClass string   `json:"priority_class"`
	Source        string   `json:"source"`
	CreatedAt     string   `json:"created_at"`
	Acceptance    []string `json:"acceptance"`
	Files         []string `json:"files"`
}

type component struct {
	id, name, inboxID string
}

type mapRow struct {
	rule, count, component string
}

func cleanCell(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "`", ""))
}

func tableRows(section string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(section, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") || strings.Contains(line, "|---") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = cleanCell(cells[i])
		}
		rows = append(rows, cells)
	}
	if len(rows) > 0 {
		rows = rows[1:]
	}
	return rows
}

func sectionOf(t *testing.T, path, heading string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("RED: cannot read %s: %v", path, err)
	}
	lines := strings.Split(string(raw), "\n")
	var out []string
	in := false
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			if in {
				break
			}
			in = strings.HasPrefix(line, heading)
			continue
		}
		if in {
			out = append(out, line)
		}
	}
	if !in && len(out) == 0 {
		t.Fatalf("RED: %s has no section %q", path, heading)
	}
	return strings.Join(out, "\n")
}

func policyDeviations(t *testing.T, root string) []mapRow {
	t.Helper()
	rows := tableRows(sectionOf(t, filepath.Join(root, policyRel), "## 11. Current deviations"))
	var out []mapRow
	for _, r := range rows {
		if len(r) < 3 {
			t.Fatalf("policy deviation row has %d cells: %v", len(r), r)
		}
		out = append(out, mapRow{rule: r[0], count: r[2]})
	}
	if len(out) < 10 {
		t.Fatalf("policy section 11 parsed to %d rows; the parser is broken", len(out))
	}
	return out
}

func planMap(t *testing.T, root string) []mapRow {
	t.Helper()
	rows := tableRows(sectionOf(t, filepath.Join(root, planRel), "## Deviation map"))
	var out []mapRow
	for _, r := range rows {
		if len(r) < 3 {
			t.Errorf("RED: deviation map row has %d cells, want rule, count, component: %v", len(r), r)
			continue
		}
		out = append(out, mapRow{rule: r[0], count: r[1], component: r[len(r)-1]})
	}
	return out
}

func planComponents(t *testing.T, root string) []component {
	t.Helper()
	rows := tableRows(sectionOf(t, filepath.Join(root, planRel), "## Components"))
	var out []component
	for _, r := range rows {
		if len(r) < 3 {
			t.Errorf("RED: component row has %d cells, want id, name, inbox item: %v", len(r), r)
			continue
		}
		out = append(out, component{id: r[0], name: r[1], inboxID: r[len(r)-1]})
	}
	return out
}

func liveInbox(t *testing.T, root string) map[string][]inboxItem {
	t.Helper()
	dir := filepath.Join(root, ".evolve", "inbox")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("cannot read %s: %v", dir, err)
	}
	byID := map[string][]inboxItem{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		var it inboxItem
		if err := json.Unmarshal(raw, &it); err != nil {
			continue
		}
		byID[it.ID] = append(byID[it.ID], it)
	}
	return byID
}

func evolveBinary(t *testing.T, root string) string {
	t.Helper()
	for _, c := range []string{filepath.Join(root, "go", "bin", "evolve"), filepath.Join(root, "go", "evolve")} {
		if acsassert.PathExists(c) {
			return c
		}
	}
	return "evolve"
}

func TestC2696_001_EveryPolicyDeviationRowMapsToAComponent(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	policy := policyDeviations(t, root)
	plan := planMap(t, root)
	for _, want := range policy {
		found := false
		for _, got := range plan {
			if got.rule == want.rule && got.count == want.count && componentRef.MatchString(got.component) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("RED: deviation row (rule %q, count %q) of %s section 11 has no row of the plan map with the same rule and count and a CC-n component", want.rule, want.count, policyRel)
		}
	}
}

func TestC2696_002_PlanMapInventsNoRowAndNamesOnlyDefinedComponents(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	policy := policyDeviations(t, root)
	defined := map[string]bool{}
	for _, c := range planComponents(t, root) {
		defined[c.id] = true
	}
	plan := planMap(t, root)
	if len(plan) == 0 {
		t.Fatalf("RED: the plan deviation map has no row")
	}
	for _, got := range plan {
		known := false
		for _, want := range policy {
			if got.rule == want.rule && got.count == want.count {
				known = true
				break
			}
		}
		if !known {
			t.Errorf("RED: map row (rule %q, count %q) matches no row of %s section 11: the plan must copy each count verbatim", got.rule, got.count, policyRel)
		}
		if !defined[got.component] {
			t.Errorf("RED: map row (rule %q) names component %q that the Components table does not define", got.rule, got.component)
		}
	}
}

func TestC2696_003_PlanDefinesTheFiveRequiredComponents(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	comps := planComponents(t, root)
	if len(comps) < 5 {
		t.Errorf("RED: %d components, want at least 5", len(comps))
	}
	seen := map[string]bool{}
	for _, c := range comps {
		if !componentRef.MatchString(c.id) {
			t.Errorf("RED: component id %q is not CC-n", c.id)
		}
		if seen[c.id] {
			t.Errorf("RED: component id %q is defined twice", c.id)
		}
		seen[c.id] = true
	}
	topics := []struct{ label, pattern string }{
		{"cli lint verb", `(?i)\blint\b`},
		{"renames with aliases", `(?i)\brename`},
		{"exit-code unification", `(?i)\bexit`},
		{"inspect verbs", `(?i)\binspect`},
		{"retirement review of dead verbs", `(?i)\b(retire|retirement|dead)\b`},
	}
	for _, topic := range topics {
		re := regexp.MustCompile(topic.pattern)
		hit := false
		for _, c := range comps {
			if re.MatchString(c.name) {
				hit = true
				break
			}
		}
		if !hit {
			t.Errorf("RED: no component name covers %s (pattern %s)", topic.label, topic.pattern)
		}
	}
}

func TestC2696_004_EachComponentHasOneCompleteInboxItemThatLinksBack(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	comps := planComponents(t, root)
	if len(comps) == 0 {
		t.Fatalf("RED: the plan defines no component")
	}
	inbox := liveInbox(t, root)
	for _, c := range comps {
		items := inbox[c.inboxID]
		if c.inboxID == "" || len(items) != 1 {
			t.Errorf("RED: component %s names inbox item %q; found %d live item(s) with that id, want exactly 1", c.id, c.inboxID, len(items))
			continue
		}
		it := items[0]
		if c.inboxID == parentItem {
			t.Errorf("RED: component %s reuses the plan task id %q as its item", c.id, parentItem)
		}
		for field, v := range map[string]string{"title": it.Title, "summary": it.Summary, "fix": it.Fix, "kind": it.Kind, "priority_class": it.PriorityClass, "source": it.Source, "created_at": it.CreatedAt} {
			if strings.TrimSpace(v) == "" {
				t.Errorf("RED: inbox item %s has an empty %s", it.ID, field)
			}
		}
		if len(it.Acceptance) == 0 || len(it.Files) == 0 {
			t.Errorf("RED: inbox item %s needs acceptance and files (acceptance=%d files=%d)", it.ID, len(it.Acceptance), len(it.Files))
		}
		text := it.Summary + " " + it.Fix + " " + it.Title
		if !strings.Contains(text, c.id) || !strings.Contains(text, planRel) {
			t.Errorf("RED: inbox item %s must name its component %s and the plan path %s in its title, summary or fix", it.ID, c.id, planRel)
		}
	}
}

func TestC2696_005_NoOrphanInboxItemClaimsThePlanWithoutAComponent(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	declared := map[string]bool{parentItem: true}
	for _, c := range planComponents(t, root) {
		if declared[c.inboxID] && c.inboxID != "" {
			t.Errorf("RED: inbox item %q is the item of two components", c.inboxID)
		}
		declared[c.inboxID] = true
	}
	var orphans []string
	for id, items := range liveInbox(t, root) {
		for _, it := range items {
			if strings.Contains(it.Summary+it.Fix, planRel) && !declared[id] {
				orphans = append(orphans, id)
			}
		}
	}
	sort.Strings(orphans)
	if len(orphans) > 0 {
		t.Errorf("RED: inbox items name the plan but no component owns them: %v", orphans)
	}
	if len(planComponents(t, root)) == 0 {
		t.Fatalf("RED: the plan defines no component")
	}
}

func TestC2696_006_PlanPassesSteLintStrict(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	sectionOf(t, filepath.Join(root, planRel), "## Deviation map")
	out, errOut, code, err := acsassert.SubprocessOutputIn(root, evolveBinary(t, root), "docs", "ste-lint", "--strict", planRel)
	if err != nil || code != 0 {
		t.Fatalf("RED: ste-lint --strict exit=%d err=%v\n%s\n%s", code, err, out, errOut)
	}
	if strings.Contains(out, "0 file(s) checked") {
		t.Fatalf("RED: ste-lint checked no file: %s", out)
	}
}

func TestC2696_007_ComponentInboxItemsPassInboxLint(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	comps := planComponents(t, root)
	if len(comps) == 0 {
		t.Fatalf("RED: the plan defines no component")
	}
	out, errOut, _, _ := acsassert.SubprocessOutputIn(root, evolveBinary(t, root), "inbox", "lint")
	for _, c := range comps {
		if strings.Contains(out+errOut, ": "+c.inboxID+":") || strings.Contains(out+errOut, "warning: "+c.inboxID) {
			t.Errorf("RED: inbox lint flags component item %s:\n%s", c.inboxID, out+errOut)
		}
	}
}

func TestC2696_008_PlanRecordsOpenQuestionsO1AndO2(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, planRel)) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	section := sectionOf(t, filepath.Join(root, planRel), "## Open questions")
	for _, needle := range []string{"O1", "NO_COLOR", "O2", "release"} {
		if !strings.Contains(section, needle) {
			t.Errorf("RED: the Open questions section does not name %q", needle)
		}
	}
}

func TestC2696_009_PlanAndItemsAreNotGitIgnoredAndLinksResolve(t *testing.T) {
	root := acsassert.RepoRoot(t)
	planPath := filepath.Join(root, planRel)
	if !acsassert.FileExists(t, planPath) {
		t.Fatalf("RED: %s does not exist", planRel)
	}
	if _, _, code, _ := acsassert.SubprocessOutputIn(root, "git", "check-ignore", "-q", planRel); code == 0 {
		t.Errorf("RED: %s is git-ignored and would be dropped at ship", planRel)
	}
	if _, _, code, _ := acsassert.SubprocessOutputIn(root, "git", "check-ignore", "-q", ".evolve/inbox/cli-conformance-component.json"); code == 0 {
		t.Errorf("RED: the live inbox path is git-ignored and an item would be dropped at ship")
	}
	raw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatalf("read plan: %v", err)
	}
	for _, m := range relLink.FindAllStringSubmatch(string(raw), -1) {
		target := m[1]
		if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
			continue
		}
		if !acsassert.PathExists(filepath.Join(filepath.Dir(planPath), target)) {
			t.Errorf("RED: relative link %q of the plan does not resolve", target)
		}
	}
}
