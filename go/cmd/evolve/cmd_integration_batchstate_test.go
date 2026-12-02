package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
)

const enforceLocalPolicy = `{"integration":{"main_source":"local"},"gates":{"main_red_stop":"enforce"}}`

func (j *localJourney) enforce(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "policy.json"), []byte(enforceLocalPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (j *localJourney) docsPR(t *testing.T) {
	t.Helper()
	j.pr(t, 1, "docs: a", "a.md", "a\n")
	if rc, _, errb := j.run("record-pr", "--pr", "1", "--class", "docs-review"); rc != 0 {
		t.Fatalf("record-pr: rc=%d %s", rc, errb)
	}
}

func TestLocalBatchRedBaseOpensTheStop(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "cover-changed", testFailOutput)
	j.docsPR(t)
	base := j.mainHead()

	rc, _, errb := j.run("batch")

	if rc != exitRefused || !strings.Contains(errb, "is not green") {
		t.Fatalf("batch rc=%d err=%q; want exit %d and the red-base refusal", rc, errb, exitRefused)
	}
	want := []baseattr.Key{{Package: core.FloorPackage, Test: "cover-changed"}, keyX}
	stop := j.stop(t)
	if !stop.Holds() || stop.MainSHA != base || !slices.Equal(stop.Keys, want) {
		t.Errorf("stop = %+v; want keys %v at %s", stop, want, base)
	}
	if j.inboxItems(t) != 1 || !slices.Contains(j.codes(), string(core.CodeMainFloorRed)) {
		t.Errorf("inbox items = %d, signals = %v; want the fix item and %s", j.inboxItems(t), j.codes(), core.CodeMainFloorRed)
	}
	j.noRemoteCalls(t)
}

func TestLocalBatchGreenBaseReleasesTheCIKeysOfTheStop(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.docsPR(t)
	seedCIStop(t, j, "build")

	rc, _, errb := j.run("batch", "--dry-run")
	if rc != 0 || !j.stop(t).Holds() {
		t.Fatalf("dry run rc=%d err=%q holds=%v; a dry run must leave the stop", rc, errb, j.stop(t).Holds())
	}
	rc, _, errb = j.run("batch")

	if rc != 0 || j.stop(t).Holds() {
		t.Errorf("batch rc=%d err=%q holds=%v; want a landing that released the stop", rc, errb, j.stop(t).Holds())
	}
	j.noRemoteCalls(t)
}

func TestLocalBatchUnderEnforceAdmitsAFixFromTheGreenTipRecord(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "go vet", "vet: x.go:1: bad\n")
	j.docsPR(t)
	j.enforce(t)
	if rc, _, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("verify rc=%d err=%q; want the red head", rc, errb)
	}
	if got := j.stop(t).Keys; !slices.Equal(got, []baseattr.Key{floorVet}) {
		t.Fatalf("keys = %v; want local-floor.vet alone", got)
	}
	floor.redOn = ""
	before := j.mainHead()

	rc, _, errb := j.run("batch", "--main-red-fix", "1")

	tip := j.mainHead()
	if rc != 0 || tip == before {
		t.Fatalf("batch rc=%d err=%q; want a landing that moves main", rc, errb)
	}
	stop := j.stop(t)
	if stop.Holds() || !strings.Contains(stop.ReleasedBy, tip) {
		t.Errorf("stop = %+v; want a release that names the tip %s", stop, tip)
	}
	for _, run := range j.keyRuns {
		if slices.Contains(run, floorVet) {
			t.Errorf("the key run got the floor key: %v", run)
		}
	}
	j.noRemoteCalls(t)
}

func TestLocalBatchStepsTheMainStateAtTheLandedHead(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.docsPR(t)
	base := j.mainHead()
	seedKeyStop(t, j, base, keyA)
	j.env.KeyRun = func(string, io.Writer) selfheal.KeyRun {
		return func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error) {
			if j.mainHead() == base {
				return []baseattr.Key{keyA}, nil
			}
			return nil, nil
		}
	}

	rc, _, errb := j.run("batch")

	landed := j.mainHead()
	if rc != 0 || landed == base {
		t.Fatalf("batch rc=%d err=%q; want a landing that moves main", rc, errb)
	}
	stop := j.stop(t)
	if stop.Holds() || !strings.Contains(stop.ReleasedBy, "local floor green at "+landed) {
		t.Errorf("stop = %+v; want a release that names the landed head %s", stop, landed)
	}
	j.noRemoteCalls(t)
}

func TestLocalBatchStopHoldProvesNoUnprovableKeyWithoutAGreenTipRecord(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "go vet", "vet: x.go:1: bad\n")
	j.enforce(t)
	head := j.mainHead()
	if rc, _, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("verify rc=%d err=%q", rc, errb)
	}
	hold := stopWiring{env: j.env, projectRoot: j.work.Dir, warn: io.Discard}.hold()
	absent := strings.Repeat("c", 40)

	_, absentErr := hold.Admit(context.Background(), head, absent)
	_, redErr := hold.Admit(context.Background(), head, head)

	for name, err := range map[string]error{"no record of the tip": absentErr, "a red record of the tip": redErr} {
		if !errors.Is(err, selfheal.ErrMainRedHold) {
			t.Errorf("%s: err = %v; want the hold", name, err)
		}
	}
	if floor.ran() == 0 || !j.stop(t).Holds() {
		t.Errorf("floor runs = %d, holds = %v", floor.ran(), j.stop(t).Holds())
	}
}

func TestLocalBatchStopHoldKeepsAKeyRunErrorWhenTheTipRecordIsGreen(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.enforce(t)
	head := j.mainHead()
	if rc, _, errb := j.run("verify"); rc != 0 {
		t.Fatalf("verify rc=%d err=%q; want a green record of the head", rc, errb)
	}
	seedKeyStop(t, j, head, floorVet, keyA)
	j.env.KeyRun = func(string, io.Writer) selfheal.KeyRun {
		return func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error) {
			return nil, errors.New("key run failed")
		}
	}
	hold := stopWiring{env: j.env, projectRoot: j.work.Dir, warn: io.Discard}.hold()

	_, err := hold.Admit(context.Background(), head, head)

	if err == nil {
		t.Fatal("Admit passed on a key-run error; want the hold, because the package keys were never proven")
	}
}

func TestLocalBatchStopHoldWarnsWhenTheTipRecordCannotBeRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		badPolicy  bool
		tip        func(j *localJourney) string
		wantReason string
	}{
		{name: "the main source cannot be read", badPolicy: true, tip: func(j *localJourney) string { return j.mainHead() }, wantReason: "proves no key"},
		{name: "the record of the tip cannot be read", tip: func(*localJourney) string { return "not-a-commit" }, wantReason: "not-a-commit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			j, _ := stepJourney(t, "", "")
			var warn strings.Builder
			w := stopWiring{env: j.env, projectRoot: j.work.Dir, warn: &warn}
			if tc.badPolicy {
				if err := os.WriteFile(filepath.Join(j.work.Dir, ".evolve", "policy.json"), []byte("{not json"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			green := w.tipFloorGreen(tc.tip(j))

			if green || !strings.Contains(warn.String(), "the tip record of") || !strings.Contains(warn.String(), tc.wantReason) {
				t.Errorf("tipFloorGreen = %v, warn %q; want false and a warning of the tip record that holds %q", green, warn.String(), tc.wantReason)
			}
		})
	}
}

func TestLocalBatchStopHoldReadsNoRecordAtGitHub(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	head := j.mainHead()
	if rc, _, errb := j.run("verify"); rc != 0 {
		t.Fatalf("verify rc=%d err=%q; want a green record of the head", rc, errb)
	}
	seedKeyStop(t, j, head, floorVet)
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "policy.json"), []byte(`{"integration":{"main_source":"github"},"gates":{"main_red_stop":"enforce"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mainsource.SetHubDeclaration(context.Background(), mainsource.SysGit(), j.work.Dir, "github"); err != nil {
		t.Fatal(err)
	}
	hold := stopWiring{env: j.env, projectRoot: j.work.Dir, warn: io.Discard}.hold()

	_, err := hold.Admit(context.Background(), head, head)

	if !errors.Is(err, selfheal.ErrMainRedHold) {
		t.Errorf("err = %v; want the hold: a record of the tip proves nothing at github", err)
	}
}
