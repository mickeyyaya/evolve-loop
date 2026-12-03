package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

const withdrawReason = "its content landed inside cl/eval-docs-m2 as another commit"

type supersededFile struct {
	Reason  string `json:"reason"`
	Landing string `json:"landing"`
	Record  struct {
		Branch string `json:"branch"`
	} `json:"record"`
}

func (j *localJourney) recordDocsReview(t *testing.T, branch string) {
	t.Helper()
	if rc, _, errb := j.run("record", "--branch", branch, "--class", "docs-review"); rc != 0 {
		t.Fatalf("record %s: rc=%d %s", branch, rc, errb)
	}
}

func (j *localJourney) recorded(t *testing.T, branch, file, body string) {
	t.Helper()
	j.branch(t, branch, "docs: "+branch, file, body)
	j.recordDocsReview(t, branch)
}

func (j *localJourney) supersededPath(branch string) string {
	dir := integration.WaveDir(j.work.Dir, integration.ConsoleWave)
	return filepath.Join(dir, "superseded", filepath.Base(integration.BranchRecordPath(dir, branch)))
}

func TestWithdrawRemovesTheRecordFromTheNextBatchAndKeepsItReadableWithItsReason(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.recorded(t, "cl/superseded", "s.md", "s\n")
	j.recorded(t, "cl/keeper", "k.md", "k\n")
	landing := j.mainHead()
	if rc, out, errb := j.run("batch", "--dry-run"); rc != 0 || !strings.Contains(out, "batch: 2 PRs") {
		t.Fatalf("before the withdrawal: rc=%d out=%q err=%q; want a batch of two", rc, out, errb)
	}

	rc, _, errb := j.run("withdraw", "--branch", "cl/superseded", "--reason", withdrawReason, "--landing", landing)

	if rc != 0 {
		t.Fatalf("withdraw rc=%d err=%q; want 0", rc, errb)
	}
	rc, out, errb := j.run("batch", "--dry-run")
	if rc != 0 || !strings.Contains(out, "batch: 1 PRs") {
		t.Errorf("after the withdrawal: rc=%d out=%q err=%q; want a batch of the one record that stayed", rc, out, errb)
	}
	if _, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef("cl/superseded")); ok {
		t.Error("the withdrawn record is still a live record")
	}
	if _, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef("cl/keeper")); !ok {
		t.Error("the withdrawal removed a record it was not asked to remove")
	}
	raw, err := os.ReadFile(j.supersededPath("cl/superseded"))
	if err != nil {
		t.Fatalf("the withdrawn record is not in the superseded store: %v", err)
	}
	var kept supersededFile
	if err := json.Unmarshal(raw, &kept); err != nil {
		t.Fatalf("the superseded file is not JSON: %v\n%s", err, raw)
	}
	if kept.Reason != withdrawReason || kept.Landing != landing || kept.Record.Branch != "cl/superseded" {
		t.Errorf("superseded file = %+v; want reason %q, landing %q and the record of cl/superseded", kept, withdrawReason, landing)
	}
}

func TestWithdrawRefusesWhatItCannotMoveAndLeavesTheOrderAlone(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.recorded(t, "cl/unit", "u.md", "u\n")
	cases := []struct {
		name string
		args []string
		rc   int
	}{
		{"a branch with no record", []string{"withdraw", "--branch", "cl/never-recorded", "--reason", withdrawReason}, exitRefused},
		{"no reason", []string{"withdraw", "--branch", "cl/unit"}, exitUsage},
		{"a blank reason", []string{"withdraw", "--branch", "cl/unit", "--reason", "  "}, exitUsage},
		{"no branch", []string{"withdraw", "--reason", withdrawReason}, exitUsage},
		{"an operand", []string{"withdraw", "--branch", "cl/unit", "--reason", withdrawReason, "extra"}, exitUsage},
	}
	for _, c := range cases {
		if rc, _, errb := j.run(c.args...); rc != c.rc || errb == "" {
			t.Errorf("%s: rc=%d err=%q, want %d and a message", c.name, rc, errb, c.rc)
		}
	}
	if _, err := os.Stat(j.supersededPath("cl/unit")); !os.IsNotExist(err) {
		t.Errorf("a refused withdrawal wrote the superseded file: %v", err)
	}
	if rc, out, _ := j.run("batch", "--dry-run"); rc != 0 || !strings.Contains(out, "batch: 1 PRs") {
		t.Errorf("after the refusals: rc=%d out=%q; want the record still in the batch", rc, out)
	}
}
