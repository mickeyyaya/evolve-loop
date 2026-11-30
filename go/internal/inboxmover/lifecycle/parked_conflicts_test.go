package lifecycle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListParkedConflicts_ListsEachParkedCopyWithItsCycle(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("origin-conflicts/cycle-1837/a.json", `{"id":"alpha"}`)
	write("origin-conflicts/cycle-1828/b.json", `{"id":"beta"}`)
	write("processing/cycle-1/c.json", `{"id":"gamma"}`)
	got, err := ListParkedConflicts(dir)
	if err != nil {
		t.Fatal(err)
	}
	var items []ParkedItem = got
	if len(items) != 2 {
		t.Fatalf("items = %+v; want the 2 parked copies only", items)
	}
	ids := map[string]int{}
	for _, it := range items {
		ids[it.ID] = it.Cycle
	}
	if ids["alpha"] != 1837 || ids["beta"] != 1828 {
		t.Errorf("ids = %v; want alpha at 1837 and beta at 1828", ids)
	}
	if none, err := ListParkedConflicts(t.TempDir()); err != nil || len(none) != 0 {
		t.Errorf("an inbox without parked copies: %+v, %v", none, err)
	}
}

func TestListParkedConflicts_ReportsAnUnreadableCycleDir(t *testing.T) {
	dir := t.TempDir()
	cycleDir := filepath.Join(dir, "origin-conflicts", "cycle-7")
	if err := os.MkdirAll(cycleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cycleDir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cycleDir, 0o755) })
	if _, err := ListParkedConflicts(dir); err == nil {
		t.Error("an unreadable parked cycle dir must surface as an error")
	}
}
