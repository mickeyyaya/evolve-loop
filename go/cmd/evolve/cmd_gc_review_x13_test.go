package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type x13StepIndexes struct {
	sweeps, reviews []int
	release         int
}

func x13IndexSteps(steps []boundaryStep) x13StepIndexes {
	idx := x13StepIndexes{release: -1}
	for i, s := range steps {
		switch {
		case s.verb == "gc" && len(s.args) > 0 && s.args[0] == "review":
			idx.reviews = append(idx.reviews, i)
		case s.verb == "gc":
			idx.sweeps = append(idx.sweeps, i)
		case s.verb == "loop-stop" && slices.Contains(s.args, "--release") && idx.release < 0:
			idx.release = i
		}
	}
	return idx
}

func x13RequireOneReviewBetweenSweepAndLaunch(t *testing.T, chain string, steps []boundaryStep, root string) {
	t.Helper()
	idx := x13IndexSteps(steps)
	if len(idx.reviews) != 1 || len(idx.sweeps) != 1 || idx.release < 0 {
		t.Fatalf("%s: reviews=%v sweeps=%v release=%d, want one review, one gc sweep and a launch release", chain, idx.reviews, idx.sweeps, idx.release)
	}
	review := steps[idx.reviews[0]]
	if idx.reviews[0] <= idx.sweeps[0] || idx.reviews[0] >= idx.release {
		t.Errorf("%s: review at %d, gc sweep at %d, launch release at %d, want sweep < review < launch", chain, idx.reviews[0], idx.sweeps[0], idx.release)
	}
	if !review.advisory {
		t.Errorf("%s: the review step must be advisory", chain)
	}
	if !slices.Contains(review.args, "--project-root") || !slices.Contains(review.args, root) {
		t.Errorf("%s: review args %v must name the project root %s", chain, review.args, root)
	}
}

func TestX13Review_TheBoundaryChainRunsTheReviewOnceAfterGCAndBeforeTheLaunch(t *testing.T) {
	root := t.TempDir()
	a := boundaryArgs{goalText: "goal", runID: "run-x13"}

	x13RequireOneReviewBetweenSweepAndLaunch(t, "boundary run", boundarySteps(a, root), root)
	x13RequireOneReviewBetweenSweepAndLaunch(t, "wave build", waveSteps(a, root, nil), root)
}

func TestX13Review_AFailingReviewStepNeverStopsTheChainBeforeTheLaunch(t *testing.T) {
	root := t.TempDir()
	steps := boundarySteps(boundaryArgs{goalText: "goal", runID: "run-x13"}, root)
	var dispatched []string
	reviewed := false
	dispatch := func(verb string, args []string, _, _ io.Writer) int {
		dispatched = append(dispatched, verb)
		if verb == "gc" && len(args) > 0 && args[0] == "review" {
			reviewed = true
			return 1
		}
		return 0
	}

	rc := runBoundarySteps(dispatch, steps, io.Discard, io.Discard)

	if rc != 0 {
		t.Errorf("the chain stopped with rc=%d after a failed review step, want 0: the step is advisory", rc)
	}
	if len(dispatched) == 0 || dispatched[len(dispatched)-1] != "loop" {
		t.Errorf("dispatched %v, want the chain to end at the loop launch", dispatched)
	}
	if !reviewed {
		t.Errorf("dispatched %v holds no gc review step", dispatched)
	}
}

func TestX13Review_TheGCVerbOfTheBinaryRecordsTheReviewAndExitsZero(t *testing.T) {
	root, _, _ := gcWorktreeEnv(t, "")
	t.Setenv("TMPDIR", t.TempDir())
	var stdout, stderr bytes.Buffer

	rc := runGC([]string{"review", "--wave", "11", "--project-root", root}, nil, &stdout, &stderr)

	if rc != cliExitOK {
		t.Fatalf("rc=%d stderr=%s, want 0", rc, stderr.String())
	}
	raw, err := os.ReadFile(filepath.Join(root, ".evolve", "gc-reviews", "wave-11.json"))
	if err != nil {
		t.Fatalf("the review wrote no record: %v", err)
	}
	var rec struct {
		Wave    int    `json:"wave"`
		Verdict string `json:"verdict"`
		Rows    []struct {
			Check, Verdict string
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil || rec.Wave != 11 || len(rec.Rows) == 0 || (rec.Verdict != "PASS" && rec.Verdict != "FAIL") {
		t.Errorf("record = %+v (%v), want wave 11, a PASS or FAIL verdict and rows", rec, err)
	}
	if !strings.Contains(stdout.String(), "gocache") {
		t.Errorf("stdout must print the rows, got:\n%s", stdout.String())
	}
}
