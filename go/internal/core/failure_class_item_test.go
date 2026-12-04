package core

import (
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispositionrouter"
	"github.com/mickeyyaya/evolve-loop/go/internal/recurrence"
)

var failureClassReplayRoot = flag.String("failure-class-replay-root", "", "state root that receives the replayed failure-class inbox")

type filedClassItem struct {
	Path       string
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Acceptance []string `json:"acceptance"`
	Recurrence int      `json:"recurrence"`
}

func applyClassBoundary(t *testing.T, root string, cycle int) {
	t.Helper()
	evolveDir := filepath.Join(root, ".evolve")
	_, err := recurrence.ApplyBoundary(recurrence.ApplyOptions{
		InboxDir:        filepath.Join(evolveDir, "inbox"),
		EscalationsPath: dispositionrouter.PendingActionsPath(filepath.Join(evolveDir, "escalations")),
		Cycle:           cycle,
		Now:             classClock().UTC(),
	})
	if err != nil {
		t.Fatalf("ApplyBoundary at cycle %d: %v", cycle, err)
	}
}

func filedClassItems(t *testing.T, root string) []filedClassItem {
	t.Helper()
	var items []filedClassItem
	err := filepath.WalkDir(filepath.Join(root, ".evolve", "inbox"), func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		item := filedClassItem{Path: path}
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}
		items = append(items, item)
		return nil
	})
	if err != nil {
		t.Fatalf("read the filed items: %v", err)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	return items
}

func itemsOfClass(items []filedClassItem, class string) []filedClassItem {
	var out []filedClassItem
	for _, it := range items {
		for _, a := range it.Acceptance {
			if strings.Contains(a, class) {
				out = append(out, it)
				break
			}
		}
	}
	return out
}

func occurrencesOfFingerprint(occurrences []FailureDigest, fingerprint string) []FailureDigest {
	var out []FailureDigest
	for _, d := range occurrences {
		if d.Fingerprint == fingerprint {
			out = append(out, d)
		}
	}
	return out
}

func distinctFingerprints(occurrences []FailureDigest) []string {
	var out []string
	for _, d := range occurrences {
		if !slices.Contains(out, d.Fingerprint) {
			out = append(out, d.Fingerprint)
		}
	}
	return out
}

func requireOneItemPerFingerprint(t *testing.T, items []filedClassItem, occurrences []FailureDigest) {
	t.Helper()
	fingerprints := distinctFingerprints(occurrences)
	if len(items) != len(fingerprints) {
		t.Fatalf("class filed %d items, want %d (one per distinct fingerprint %v)", len(items), len(fingerprints), fingerprints)
	}
	for _, fp := range fingerprints {
		var owners []filedClassItem
		for _, it := range items {
			if strings.Contains(it.Summary, fp) {
				owners = append(owners, it)
			}
		}
		if len(owners) != 1 {
			t.Errorf("fingerprint %s appears in %d item summaries, want exactly 1", fp, len(owners))
			continue
		}
		requireActionableClassItem(t, owners[0], occurrencesOfFingerprint(occurrences, fp))
	}
}

func requireActionableClassItem(t *testing.T, it filedClassItem, occurrences []FailureDigest) {
	t.Helper()
	if strings.TrimSpace(it.Title) == "" {
		t.Errorf("item %s has no title", it.ID)
	}
	lines := strings.Split(it.Summary, "\n")
	for _, d := range occurrences {
		phase, _, _ := strings.Cut(d.Fingerprint, "|")
		if !summaryLineNames(lines, strconv.Itoa(d.Cycle), phase, d.Checks) {
			t.Errorf("item %s summary has no line naming cycle %d, phase %q and checks %v:\n%s", it.ID, d.Cycle, phase, d.Checks, it.Summary)
		}
	}
	class := occurrences[len(occurrences)-1].ClassFingerprint
	named := false
	for _, a := range it.Acceptance {
		named = named || strings.Contains(a, class)
	}
	if !named {
		t.Errorf("item %s acceptance %q does not name the class %q that must stop recurring", it.ID, it.Acceptance, class)
	}
}

func summaryLineNames(lines []string, cycle, phase string, checks []string) bool {
	for _, line := range lines {
		ok := strings.Contains(line, cycle) && strings.Contains(line, phase)
		for _, c := range checks {
			ok = ok && strings.Contains(line, c)
		}
		if ok {
			return true
		}
	}
	return false
}

func requireConsoleFilesOneItemPerFingerprint(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	var occurrences []FailureDigest
	for _, c := range []int{2043, 2046, 2055} {
		occurrences = append(occurrences, sealClassCycle(t, root, classCycle{c, "pipeline-code"}))
	}
	third := occurrences[2]
	if third.ClassRoute != dispositionrouter.RouteConsole || len(third.Checks) == 0 {
		t.Fatalf("fixture drifted: third occurrence route %q checks %v; want console with named checks", third.ClassRoute, third.Checks)
	}

	applyClassBoundary(t, root, 2055)

	requireOneItemPerFingerprint(t, itemsOfClass(filedClassItems(t, root), third.ClassFingerprint), occurrences)
}

func requireFurtherOccurrenceUpdatesItsItem(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	var occurrences []FailureDigest
	for _, c := range []int{2043, 2046, 2055} {
		occurrences = append(occurrences, sealClassCycle(t, root, classCycle{c, "pipeline-code"}))
	}
	class := occurrences[2].ClassFingerprint
	applyClassBoundary(t, root, 2055)
	before := itemsOfClass(filedClassItems(t, root), class)
	requireOneItemPerFingerprint(t, before, occurrences)
	pathOf := map[string]string{}
	for _, d := range occurrences {
		for _, it := range before {
			if strings.Contains(it.Summary, d.Fingerprint) {
				pathOf[d.Fingerprint] = it.Path
			}
		}
	}

	fourth := sealClassCycle(t, root, classCycle{2060, "pipeline-code"})
	if fourth.ClassFingerprint != class || fourth.ClassRoute != dispositionrouter.RouteConsole || fourth.Fingerprint != occurrences[0].Fingerprint {
		t.Fatalf("fixture drifted: cycle 2060 class %q route %q fingerprint %q; want the class, console and the fingerprint of cycle 2043", fourth.ClassFingerprint, fourth.ClassRoute, fourth.Fingerprint)
	}
	applyClassBoundary(t, root, 2060)

	after := itemsOfClass(filedClassItems(t, root), class)
	all := append(occurrences, fourth)
	requireOneItemPerFingerprint(t, after, all)
	for _, it := range after {
		for fp, path := range pathOf {
			if strings.Contains(it.Summary, fp) && it.Path != path {
				t.Errorf("the item of fingerprint %s moved from %s to %s; want the same file updated", fp, path, it.Path)
			}
		}
	}
}

func TestFailureClassItem_TheConsoleItemNamesEachOccurrenceAndTheClassToStop(t *testing.T) {
	t.Parallel()
	requireConsoleFilesOneItemPerFingerprint(t)
}

func TestFailureClassItem_TheConsoleFilesOneItemPerFingerprintNamingItsOccurrencesAndTheClassToStop(t *testing.T) {
	t.Parallel()
	requireConsoleFilesOneItemPerFingerprint(t)
}

func TestFailureClassItem_AFurtherOccurrenceUpdatesTheSameItem(t *testing.T) {
	t.Parallel()
	requireFurtherOccurrenceUpdatesItsItem(t)
}

func TestFailureClassItem_AFurtherOccurrenceOfAFingerprintUpdatesItsItem(t *testing.T) {
	t.Parallel()
	requireFurtherOccurrenceUpdatesItsItem(t)
}

type replayClass struct {
	phase, preClass string
	occurrences     int
}

var replayClasses = []replayClass{
	{"tdd", "infra-error", 1}, {"ship", "infra-error", 1}, {"scout", "infra-error", 1}, {"build", "infra-error", 1},
	{"tdd", "gate-block", 2}, {"audit", "infra-error", 1}, {"build", "gate-block", 1}, {"triage", "gate-block", 1}, {"ship", "gate-block", 1},
}

var replayReasons = map[string]string{
	"infra-error": "bridge quota exhausted (85); infra teardown mid-phase",
	"gate-block":  "EGPS floor blocked ship: red_count=1 (egps-v11)",
}

func sealReplayCycle(t *testing.T, root string, cycle int, c replayClass) FailureDigest {
	t.Helper()
	return sealCauseCycle(t, root, causeCycle{cycle, c.phase, replayReasons[c.preClass], "infra", "console"})
}

func TestFailureClassItem_TheNineClassReplay(t *testing.T) {
	t.Parallel()
	root := *failureClassReplayRoot
	if root == "" {
		root = t.TempDir()
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	byItem := map[string][]FailureDigest{}
	cycle := 3000
	for _, c := range replayClasses {
		for i := 0; i < c.occurrences; i++ {
			cycle++
			d := sealReplayCycle(t, root, cycle, c)
			byItem[d.ClassFingerprint] = append(byItem[d.ClassFingerprint], d)
			applyClassBoundary(t, root, cycle)
		}
	}
	if len(byItem) != len(replayClasses) {
		t.Fatalf("the replay made %d classes, want %d", len(byItem), len(replayClasses))
	}

	all := filedClassItems(t, root)
	if len(all) != len(replayClasses) {
		t.Fatalf("the replay filed %d items, want %d (one per class)", len(all), len(replayClasses))
	}
	for class, occurrences := range byItem {
		requireOneItemPerFingerprint(t, itemsOfClass(all, class), occurrences)
	}
}
