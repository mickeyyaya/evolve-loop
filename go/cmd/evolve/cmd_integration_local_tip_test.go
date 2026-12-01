package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

const durableACSArgv = "go test -count=1 -tags acs ./acs/regression/..."

type tipRun struct {
	tip  string
	argv string
}

func (j *localJourney) recordTipRuns(failWhen func(dir, argv string) bool) *[]tipRun {
	var runs []tipRun
	j.env.Run = func(_ context.Context, dir string, argv ...string) (string, int, error) {
		j.mu.Lock()
		defer j.mu.Unlock()
		line := strings.Join(argv, " ")
		head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if err != nil {
			return "", 0, err
		}
		runs = append(runs, tipRun{tip: strings.TrimSpace(string(head)), argv: line})
		if failWhen != nil && failWhen(dir, line) {
			return "red\n", 1, nil
		}
		return "", 0, nil
	}
	return &runs
}

func (j *localJourney) goModule(t *testing.T) {
	t.Helper()
	j.work.Write("go/go.mod", "module example.test/m\n\ngo 1.23\n")
	j.work.Git("add", "go/go.mod")
	j.work.Git("commit", "-q", "-m", "chore: module")
}

func (j *localJourney) reviewedGoBranch(t *testing.T, name, file string) {
	t.Helper()
	parent := strings.TrimSpace(j.work.Git("rev-parse", "main"))
	j.branch(t, name, "feat: "+name, file, "package "+filepath.Base(filepath.Dir(file))+"\n")
	head := strings.TrimSpace(j.work.Git("rev-parse", name))
	j.reviewChange(t, parent, head, strings.ReplaceAll(name, "/", "-"))
	if rc, _, errb := j.run("record", "--branch", name, "--reviewed"); rc != 0 {
		t.Fatalf("record %s: rc=%d %s", name, rc, errb)
	}
}

func TestIntegrationBatchLocalTestsTheTipOnce(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.goModule(t)
	runs := j.recordTipRuns(nil)
	for _, pkg := range []string{"a", "b", "c"} {
		j.reviewedGoBranch(t, "cl/"+pkg, "go/internal/"+pkg+"/"+pkg+".go")
	}
	before := j.mainHead()

	rc, out, errb := j.run("batch")

	if rc != 0 {
		t.Fatalf("batch rc=%d out=%q err=%q", rc, out, errb)
	}
	if after := j.mainHead(); strings.TrimSpace(j.work.Git("rev-list", "--count", before+".."+after)) != "3" {
		t.Fatalf("main did not take the three records: %s -> %s", before, j.mainHead())
	}
	perTip := map[string][]string{}
	for _, r := range *runs {
		perTip[r.tip] = append(perTip[r.tip], r.argv)
		for _, pkg := range []string{"a", "b", "c"} {
			if strings.HasSuffix(r.argv, "./internal/"+pkg+"/...") {
				t.Errorf("a package command ran: %q", r.argv)
			}
		}
	}
	if len(perTip) != 2 {
		t.Fatalf("commands ran on %d commits, want the base and the one tip: %v", len(perTip), perTip)
	}
	for tip, argvs := range perTip {
		counts := map[string]int{}
		for _, a := range argvs {
			counts[a]++
		}
		for a, n := range counts {
			if n != 1 {
				t.Errorf("%q ran %d times on %s, want once", a, n, tip)
			}
		}
		if len(argvs) != 7 {
			t.Errorf("%s ran %d pack commands, want 7: %v", tip, len(argvs), argvs)
		}
	}
	if len(j.ghCalls) != 0 {
		t.Errorf("gh calls: %v", j.ghCalls)
	}
	for _, name := range []string{"cl/a", "cl/b", "cl/c"} {
		if rec, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef(name)); !ok || !rec.LandedLocal() {
			t.Errorf("record %s = %+v, %v; want landed_local", name, rec, ok)
		}
	}
}

func TestIntegrationBatchLocalRunsTheDurableACSTier(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.goModule(t)
	runs := j.recordTipRuns(func(dir, argv string) bool {
		_, err := os.Stat(filepath.Join(dir, "acs", "regression", "x", "x_test.go"))
		return argv == durableACSArgv && err == nil
	})
	j.reviewedGoBranch(t, "cl/x", "go/acs/regression/x/x_test.go")
	before := j.mainHead()

	rc, _, errb := j.run("batch")

	if rc == 0 || j.mainHead() != before {
		t.Fatalf("batch rc=%d err=%q moved main %v; want a refusal and main unmoved", rc, errb, j.mainHead() != before)
	}
	if !slices.ContainsFunc(*runs, func(r tipRun) bool { return r.argv == durableACSArgv }) {
		t.Fatalf("no run of the durable ACS argv: %v", *runs)
	}
	rec, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef("cl/x"))
	if !ok || rec.LandedLocal() {
		t.Fatalf("record = %+v, %v; want a record that did not land", rec, ok)
	}
	briefs, _ := filepath.Glob(filepath.Join(integration.WaveDir(j.work.Dir, integration.ConsoleWave), "*.brief.txt"))
	if len(briefs) != 1 {
		t.Fatalf("briefs = %v, want one", briefs)
	}
	brief, err := os.ReadFile(briefs[0])
	if err != nil || !strings.Contains(string(brief), "batch 1, tip ") {
		t.Errorf("brief = %q, %v; want the batch number and the tip", brief, err)
	}
}
