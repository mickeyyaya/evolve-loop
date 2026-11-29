package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
)

func gcBindCycle(t *testing.T, projectRoot string, cycle int) {
	t.Helper()
	c := continuation.Continuation{Branch: "cycle-bound-lane", Cycle: cycle}
	if err := continuation.WriteRegistryEntry(projectRoot, "scope-bound", c); err != nil {
		t.Fatal(err)
	}
}

func gcArchivedRun(t *testing.T, projectRoot, name string, ageDays int) string {
	t.Helper()
	dir := filepath.Join(projectRoot, ".evolve", "archive", "runs", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	mtime := time.Now().Add(-time.Duration(ageDays) * 24 * time.Hour)
	if err := os.Chtimes(dir, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestX1b_RunGCKeepsTheRunDirOfAContinuationBoundCycleOnBothBranches(t *testing.T) {
	cases := []struct {
		name    string
		policy  string
		movedTo string
	}{
		{name: "delete branch", policy: `{"runs":{"delete_after_days":14}}`},
		{name: "archive branch", policy: `{"runs":{"archive_after_days":14}}`, movedTo: filepath.Join(".evolve", "archive", "runs", "cycle-11")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			projectRoot, _, _ := gcWorktreeEnv(t, "")
			gctest.FakeGoCache(t)
			dirs := gctest.AgedRunDirs(t, projectRoot, 12)
			gctest.WritePolicy(t, projectRoot, tc.policy)
			gcBindCycle(t, projectRoot, 12)
			bound, unbound := dirs[11], dirs[10]

			var stdout, stderr bytes.Buffer
			runGC([]string{"--dry-run", "--project-root", projectRoot}, nil, &stdout, &stderr)
			if strings.Contains(stdout.String(), bound) {
				t.Errorf("--dry-run plans the run dir of a continuation-bound cycle:\n%s", stdout.String())
			}

			stdout.Reset()
			runGC([]string{"--project-root", projectRoot}, nil, &stdout, &stderr)
			if _, err := os.Stat(bound); err != nil {
				t.Errorf("evolve gc removed the run dir of a continuation-bound cycle: %v\n%s", err, stdout.String())
			}
			if _, err := os.Stat(unbound); !os.IsNotExist(err) {
				t.Errorf("evolve gc kept the unbound run dir past the ladder: %v\n%s", err, stdout.String())
			}
			if tc.movedTo != "" {
				if _, err := os.Stat(filepath.Join(projectRoot, tc.movedTo)); err != nil {
					t.Errorf("the archive branch did not move the unbound run dir to %s: %v", tc.movedTo, err)
				}
			}
		})
	}
}

func TestX1b_GCCheckOnlyRunDirsListsEachRunDirWithItsRule(t *testing.T) {
	projectRoot, _, _ := gcWorktreeEnv(t, "")
	dirs := gctest.AgedRunDirs(t, projectRoot, 12)
	gctest.WritePolicy(t, projectRoot, `{"runs":{"delete_after_days":14,"archive_retention_days":30}}`)
	gcBindCycle(t, projectRoot, 12)
	expired := gcArchivedRun(t, projectRoot, "cycle-90", 40)
	young := gcArchivedRun(t, projectRoot, "cycle-91", 5)

	var stdout, stderr bytes.Buffer
	rc := runGC([]string{"check", "--only", "rundirs", "--json", "--project-root", projectRoot}, nil, &stdout, &stderr)
	if rc != cliExitOK {
		t.Fatalf("check --only rundirs rc=%d stderr=%s", rc, stderr.String())
	}
	var rep gc.CheckReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode report: %v\n%s", err, stdout.String())
	}
	if len(rep.Checks) != 1 || rep.Checks[0].Name != "rundirs" {
		t.Fatalf("report = %+v, want the one rundirs check", rep)
	}
	got := map[string]gc.CheckItem{}
	for _, it := range rep.Checks[0].Items {
		got[it.Subject] = it
	}
	for i, dir := range dirs {
		it, listed := got[dir]
		if !listed || it.Rule == "" {
			t.Errorf("run dir %s is missing from the report or has no rule: %+v", filepath.Base(dir), it)
			continue
		}
		switch {
		case i == 11 && (it.Action != "keep" || it.Rule != "runs.continuation_bound"):
			t.Errorf("bound run dir item = %+v, want keep by runs.continuation_bound", it)
		case i == 10 && (it.Action != "delete" || it.Rule != "runs.delete_after_days"):
			t.Errorf("unbound old run dir item = %+v, want delete by runs.delete_after_days", it)
		case i < 10 && it.Action != "keep":
			t.Errorf("run dir inside keep_full item = %+v, want keep", it)
		}
	}
	if it := got[expired]; it.Action != "delete" || it.Rule != "runs.archive_retention_days" {
		t.Errorf("expired archived run item = %+v, want delete by runs.archive_retention_days", it)
	}
	if it := got[young]; it.Action != "keep" || it.Rule != "runs.archive_within_retention" {
		t.Errorf("young archived run item = %+v, want keep by runs.archive_within_retention", it)
	}

	stdout.Reset()
	stderr.Reset()
	rc = runGC([]string{"check", "--only", "rundirs", "--project-root", projectRoot}, nil, &stdout, &stderr)
	if rc != cliExitOK || !strings.Contains(stdout.String(), "check rundirs:") || !strings.Contains(stdout.String(), "[rule=runs.continuation_bound]") || !strings.Contains(stdout.String(), "[rule=runs.archive_retention_days]") {
		t.Errorf("text report rc=%d does not print each run dir with its rule:\n%s\nstderr=%s", rc, stdout.String(), stderr.String())
	}
}

func TestX1b_GCCheckNamesTheRunDirCheckAmongTheValidOnes(t *testing.T) {
	projectRoot, _, _ := gcWorktreeEnv(t, "")
	var stdout, stderr bytes.Buffer

	rc := runGC([]string{"check", "--only", "bogus", "--project-root", projectRoot}, nil, &stdout, &stderr)

	if rc != cliExitUsage || !strings.Contains(stderr.String(), "rundirs") {
		t.Errorf("unknown check: rc=%d stderr=%q, want usage that names rundirs among the valid checks", rc, stderr.String())
	}
}
