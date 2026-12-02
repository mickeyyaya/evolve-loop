package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestShipMainRedSourceReadsTheVerdictRecordAtLocal(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "cover-changed", testFailOutput)
	head := j.mainHead()
	if rc, out, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("verify rc=%d out=%q err=%q", rc, out, errb)
	}
	main, err := mainsource.Resolve(context.Background(), j.work.Dir)
	if err != nil {
		t.Fatal(err)
	}

	run, err := shipMainCIOf(main, j.work.Dir, io.Discard)(context.Background(), head)

	recordPath := filepath.Join(j.evolveDir(), localCIDir, head+".json")
	if err != nil || run.Status != ciwatch.StatusCompleted || run.Conclusion != "failure" || run.HeadSHA != head || !isRecordFile(t, run.RunURL, recordPath) {
		t.Fatalf("run = %+v, err %v, want the red record %s of the head", run, err, recordPath)
	}
	var keys []baseattr.Key
	for _, row := range run.FailingTests {
		keys = append(keys, baseattr.Key{Package: row.Package, Test: row.Test})
	}
	want := []baseattr.Key{{Package: core.FloorPackage, Test: "cover-changed"}, keyX}
	if !slices.Equal(keys, want) {
		t.Errorf("rows = %v, want %v", keys, want)
	}
}

func isRecordFile(t *testing.T, a, b string) bool {
	t.Helper()
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func TestShipMainRedSourceAtGitHubStillReadsGitHub(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	head := j.mainHead()
	if rc, _, errb := j.run("verify"); rc != 0 {
		t.Fatalf("verify rc=%d err=%q; want a green record of the head", rc, errb)
	}
	main, err := mainsource.Resolve(context.Background(), j.work.Dir)
	if err != nil {
		t.Fatal(err)
	}
	main.Source = policy.MainSourceGitHub

	run, _ := shipMainCIOf(main, j.work.Dir, io.Discard)(context.Background(), head)

	recordPath := filepath.Join(j.evolveDir(), localCIDir, head+".json")
	if isRecordFile(t, run.RunURL, recordPath) || run.Status == ciwatch.StatusCompleted {
		t.Errorf("run = %+v, want the GitHub fetcher at the github source, never the local record %s that exists for the head", run, recordPath)
	}
}

func TestClassifyLocalCIReadsThePlaneAtLocalAndNothingAtGitHub(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)

	plane, err := filepath.EvalSymlinks(j.work.Dir)
	if err != nil {
		t.Fatal(err)
	}

	ci, local, err := classifyLocalCI(j.work.Dir, io.Discard)

	if err != nil || !local || ci.Dir != filepath.Join(plane, ".evolve", localCIDir) || ci.Repo.Dir != plane || len(ci.Pack) == 0 {
		t.Errorf("ci = %+v, local %v, err %v, want the pack and the records of the plane", ci, local, err)
	}
	github := newLocalJourney(t, "")
	if _, local, err := classifyLocalCI(github.work.Dir, io.Discard); err != nil || local {
		t.Errorf("github: local %v, err %v, want the github source", local, err)
	}
}

func TestClassifyLocalCIReportsAnUnreadableSource(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, local, err := classifyLocalCI(root, io.Discard)

	if err == nil || local {
		t.Errorf("local %v, err %v, want a main source error", local, err)
	}
}

func TestLandDepsWiresTheLocalClassifySource(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)

	if _, local, err := landDeps().LocalCI(j.work.Dir, io.Discard); err != nil || !local {
		t.Errorf("local %v, err %v, want landDeps to read the local source", local, err)
	}
}
