package gc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
)

type runDirsWorld struct {
	t         *testing.T
	root      string
	evolveDir string
}

func newRunDirsWorld(t *testing.T) runDirsWorld {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return runDirsWorld{t: t, root: root, evolveDir: evolveDir}
}

func (w runDirsWorld) runDir(parts []string, ageDays int) string {
	w.t.Helper()
	dir := filepath.Join(append([]string{w.evolveDir}, parts...)...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{}`), 0o644); err != nil {
		w.t.Fatal(err)
	}
	mtime := time.Now().Add(-time.Duration(ageDays) * 24 * time.Hour)
	if err := os.Chtimes(dir, mtime, mtime); err != nil {
		w.t.Fatal(err)
	}
	return dir
}

func (w runDirsWorld) run(name string, ageDays int) string {
	return w.runDir([]string{"runs", name}, ageDays)
}

func (w runDirsWorld) archived(name string, ageDays int) string {
	return w.runDir([]string{"archive", "runs", name}, ageDays)
}

func (w runDirsWorld) bindCycle(cycle int) {
	w.t.Helper()
	c := continuation.Continuation{Branch: "cycle-bound-lane", Cycle: cycle}
	if err := continuation.WriteRegistryEntry(w.root, "scope-bound", c); err != nil {
		w.t.Fatal(err)
	}
}

func (w runDirsWorld) policy(raw string) Policy {
	w.t.Helper()
	var pol Policy
	if err := json.Unmarshal([]byte(raw), &pol); err != nil {
		w.t.Fatal(err)
	}
	return pol
}

func (w runDirsWorld) context(pol Policy) CheckContext {
	return CheckContext{ProjectRoot: w.root, EvolveDir: w.evolveDir, Policy: pol}
}

func runDirsCheckFor(t *testing.T) Check {
	t.Helper()
	sel, err := SelectChecks("rundirs")
	if err != nil || len(sel) != 1 || sel[0].Name() != "rundirs" {
		t.Fatalf("SelectChecks(rundirs) = %v, %v; want the one run-dir check", sel, err)
	}
	return sel[0]
}

func scanBySubject(t *testing.T, chk Check, cc CheckContext) map[string]CheckItem {
	t.Helper()
	items, err := chk.Scan(context.Background(), cc)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	bySubject := make(map[string]CheckItem, len(items))
	for _, it := range items {
		if _, dup := bySubject[it.Subject]; dup {
			t.Errorf("run dir %s is listed twice: %+v", it.Subject, items)
		}
		bySubject[it.Subject] = it
	}
	return bySubject
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestRunDirsCheck_ARunDirOfAContinuationBoundCycleStaysPastTheLadder(t *testing.T) {
	cases := []struct {
		name       string
		policy     string
		wantAction string
		wantRule   string
		movedTo    []string
	}{
		{
			name:       "delete branch",
			policy:     `{"runs":{"keep_full":1,"delete_after_days":14}}`,
			wantAction: "delete",
			wantRule:   "runs.delete_after_days",
		},
		{
			name:       "archive branch",
			policy:     `{"runs":{"keep_full":1,"archive_after_days":14}}`,
			wantAction: "archive",
			wantRule:   "runs.archive_after_days",
			movedTo:    []string{"archive", "runs", "cycle-2"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newRunDirsWorld(t)
			newest := w.run("cycle-3", 1)
			bound := w.run("cycle-1", 30)
			unbound := w.run("cycle-2", 30)
			w.bindCycle(1)
			chk := runDirsCheckFor(t)
			cc := w.context(w.policy(tc.policy))

			items := scanBySubject(t, chk, cc)
			if got := items[bound]; got.Action != "keep" || got.Rule != "runs.continuation_bound" {
				t.Errorf("bound run dir item = %+v, want keep by runs.continuation_bound", got)
			}
			if got := items[unbound]; got.Action != tc.wantAction || got.Rule != tc.wantRule {
				t.Errorf("unbound run dir item = %+v, want %s by %s", got, tc.wantAction, tc.wantRule)
			}

			if err := chk.Apply(context.Background(), cc); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if !exists(bound) || !exists(newest) {
				t.Errorf("Apply removed a run dir the ladder must keep: bound=%v newest=%v", exists(bound), exists(newest))
			}
			if exists(unbound) {
				t.Errorf("Apply left the unbound run dir %s in place", unbound)
			}
			if tc.movedTo != nil && !exists(filepath.Join(append([]string{w.evolveDir}, tc.movedTo...)...)) {
				t.Errorf("the archive branch did not move the unbound run dir to %v", tc.movedTo)
			}
		})
	}
}

func TestRunDirsCheck_ABoundCycleIsFoundByTheBranchLeafWhenTheRegistryCycleIsZero(t *testing.T) {
	w := newRunDirsWorld(t)
	w.run("cycle-9", 1)
	bound := w.run("cycle-4", 30)
	c := continuation.Continuation{Branch: "cycle-lane-4"}
	if err := continuation.WriteRegistryEntry(w.root, "scope-leaf", c); err != nil {
		t.Fatal(err)
	}
	cc := w.context(w.policy(`{"runs":{"keep_full":1,"delete_after_days":14}}`))

	items := scanBySubject(t, runDirsCheckFor(t), cc)

	if got := items[bound]; got.Action != "keep" || got.Rule != "runs.continuation_bound" {
		t.Errorf("run dir bound through the branch leaf = %+v, want keep by runs.continuation_bound", got)
	}
}

func TestRunDirsCheck_AnArchivedRunOlderThanTheRetentionGoes(t *testing.T) {
	w := newRunDirsWorld(t)
	expired := w.archived("cycle-1", 40)
	expiredCollision := w.archived("cycle-3.1", 45)
	young := w.archived("cycle-2", 10)
	siblingArchive := w.runDir([]string{"archive", "worktrees", "cycle-9"}, 400)
	chk := runDirsCheckFor(t)
	cc := w.context(w.policy(`{"runs":{"archive_retention_days":30}}`))

	items := scanBySubject(t, chk, cc)
	for _, gone := range []string{expired, expiredCollision} {
		if got := items[gone]; got.Action != "delete" || got.Rule != "runs.archive_retention_days" {
			t.Errorf("expired archived run item = %+v, want delete by runs.archive_retention_days", got)
		}
	}
	if got := items[young]; got.Action != "keep" || got.Rule != "runs.archive_within_retention" {
		t.Errorf("young archived run item = %+v, want keep by runs.archive_within_retention", got)
	}
	if _, listed := items[siblingArchive]; listed {
		t.Errorf("the check lists %s: only archive/runs is its subject", siblingArchive)
	}

	if err := chk.Apply(context.Background(), cc); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if exists(expired) || exists(expiredCollision) {
		t.Errorf("Apply kept an archived run past the retention: %v %v", exists(expired), exists(expiredCollision))
	}
	if !exists(young) || !exists(siblingArchive) {
		t.Errorf("Apply removed what the retention does not own: young=%v siblingArchive=%v", exists(young), exists(siblingArchive))
	}
}

func TestRunDirsCheck_TheArchiveRetentionHasANinetyDayDefault(t *testing.T) {
	w := newRunDirsWorld(t)
	old := w.archived("cycle-1", 100)
	recent := w.archived("cycle-2", 60)
	chk := runDirsCheckFor(t)
	cc := w.context(Policy{})

	if err := chk.Apply(context.Background(), cc); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if exists(old) {
		t.Errorf("a run archived 100 days ago survives the default retention")
	}
	if !exists(recent) {
		t.Errorf("a run archived 60 days ago went before the default retention")
	}
}

func TestRunDirsCheck_TheReportListsEachRunDirWithItsRule(t *testing.T) {
	w := newRunDirsWorld(t)
	newest := w.run("cycle-6", 1)
	recent := w.run("cycle-5", 3)
	toArchive := w.run("cycle-4", 10)
	toDelete := w.run("cycle-3", 30)
	bound := w.run("cycle-2", 30)
	live := w.run("cycle-1", 40)
	w.bindCycle(2)
	state := `{"cycle_id":1,"workspace_path":` + quoteJSON(t, live) + `}`
	if err := os.WriteFile(filepath.Join(w.evolveDir, "cycle-state.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	cc := w.context(w.policy(`{"runs":{"keep_full":1,"archive_after_days":7,"delete_after_days":14}}`))

	items := scanBySubject(t, runDirsCheckFor(t), cc)

	want := map[string][2]string{
		newest:    {"keep", "runs.keep_full"},
		recent:    {"keep", "runs.within_retention"},
		toArchive: {"archive", "runs.archive_after_days"},
		toDelete:  {"delete", "runs.delete_after_days"},
		bound:     {"keep", "runs.continuation_bound"},
		live:      {"keep", "runs.live"},
	}
	for dir, wantItem := range want {
		got, listed := items[dir]
		if !listed {
			t.Errorf("run dir %s is not listed", filepath.Base(dir))
			continue
		}
		if got.Action != wantItem[0] || got.Rule != wantItem[1] {
			t.Errorf("%s item = %+v, want %s by %s", filepath.Base(dir), got, wantItem[0], wantItem[1])
		}
		if got.Evidence == "" || got.Evidence == got.Rule || got.Evidence == got.Action {
			t.Errorf("%s evidence %q must state why, apart from the rule and the action", filepath.Base(dir), got.Evidence)
		}
	}
	if len(items) != len(want) {
		t.Errorf("report has %d items for %d run dirs: %+v", len(items), len(want), items)
	}
}

func TestRunDirsCheck_AnEvolveDirWithoutRunsScansToNothing(t *testing.T) {
	w := newRunDirsWorld(t)
	chk := runDirsCheckFor(t)
	cc := w.context(Policy{})

	items, err := chk.Scan(context.Background(), cc)

	if err != nil || len(items) != 0 {
		t.Errorf("Scan = %+v, %v; want no items and no error", items, err)
	}
	if err := chk.Apply(context.Background(), cc); err != nil {
		t.Errorf("Apply: %v", err)
	}
}

func quoteJSON(t *testing.T, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
