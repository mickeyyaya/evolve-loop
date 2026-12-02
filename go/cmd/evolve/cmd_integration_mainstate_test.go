package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	testFailOutput = "--- FAIL: TestX (0.00s)\nFAIL\tp\n"
	oldGitHubMain  = "408b3ad5a1b2c3d4e5f60718293a4b5c6d7e8f90"
)

type scriptedFloor struct {
	mu     sync.Mutex
	redOn  string
	output string
	argvs  []string
}

func (f *scriptedFloor) run(_ context.Context, _ string, argv ...string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(argv, " ")
	f.argvs = append(f.argvs, line)
	if f.redOn != "" && strings.Contains(line, f.redOn) {
		return f.output, 2, nil
	}
	return "", 0, nil
}

func (f *scriptedFloor) ran() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.argvs)
}

func stepJourney(t *testing.T, redOn, output string) (*localJourney, *scriptedFloor) {
	t.Helper()
	j := newLocalJourney(t, localPolicy)
	floor := &scriptedFloor{redOn: redOn, output: output}
	j.env.Run = floor.run
	return j, floor
}

func (j *localJourney) evolveDir() string { return filepath.Join(j.work.Dir, ".evolve") }

func (j *localJourney) stop(t *testing.T) mainstop.Stop {
	t.Helper()
	stop, _, err := mainstop.Read(j.evolveDir())
	if err != nil {
		t.Fatal(err)
	}
	return stop
}

func (j *localJourney) stopBytes() string {
	raw, _ := os.ReadFile(filepath.Join(j.evolveDir(), "main-red-stop.json"))
	return string(raw)
}

func (j *localJourney) inboxItems(t *testing.T) int {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(j.evolveDir(), "inbox", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return len(paths)
}

func (j *localJourney) noRemoteCalls(t *testing.T) {
	t.Helper()
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.ghCalls) != 0 {
		t.Errorf("gh calls: %v", j.ghCalls)
	}
	for _, call := range j.gitCalls {
		first, _, _ := strings.Cut(call, " ")
		if slices.Contains([]string{"push", "fetch", "ls-remote", "pull", "clone"}, first) || strings.Contains(call, "origin") {
			t.Errorf("git call that reaches a remote: %q", call)
		}
	}
}

func seedCIStop(t *testing.T, j *localJourney, jobs ...string) {
	t.Helper()
	if _, err := core.OpenMainCIRedStop(j.work.Dir, core.MainCIRed{Main: oldGitHubMain, Failed: jobs}); err != nil {
		t.Fatal(err)
	}
}

func seedKeyStop(t *testing.T, j *localJourney, main string, keys ...baseattr.Key) {
	t.Helper()
	if _, err := core.OpenMainRedStop(j.work.Dir, baseattr.Verdict{MainRed: keys, Main: main}); err != nil {
		t.Fatal(err)
	}
}

var (
	floorVet = baseattr.Key{Package: core.FloorPackage, Test: "vet"}
	keyA     = baseattr.Key{Package: "p", Test: "A"}
	keyB     = baseattr.Key{Package: "p", Test: "B"}
	keyX     = baseattr.Key{Package: "p", Test: "TestX"}
)

func TestMainVerifyRedOpensStopWithPackageKeys(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "cover-changed", testFailOutput)
	head := j.mainHead()

	rc, out, errb := j.run("verify")

	if rc != exitRefused || out != head+" tier cover-changed red\n" {
		t.Fatalf("verify rc=%d out=%q err=%q; want exit %d and the red line", rc, out, errb, exitRefused)
	}
	stop := j.stop(t)
	want := []baseattr.Key{{Package: core.FloorPackage, Test: "cover-changed"}, keyX}
	if !stop.Holds() || stop.MainSHA != head || !slices.Equal(stop.Keys, want) {
		t.Errorf("stop = %+v; want keys %v at %s", stop, want, head)
	}
	if j.inboxItems(t) != 1 {
		t.Errorf("inbox items = %d, want the one fix item", j.inboxItems(t))
	}
	if !slices.Contains(j.codes(), string(core.CodeMainFloorRed)) {
		t.Errorf("signals = %v; want %s", j.codes(), core.CodeMainFloorRed)
	}
	j.noRemoteCalls(t)
}

func TestMainVerifyRedVetTierOpensStopWithFloorKey(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "go vet", "vet: x.go:1: bad\n")

	rc, _, errb := j.run("verify")

	if rc != exitRefused {
		t.Fatalf("verify rc=%d err=%q", rc, errb)
	}
	if got := j.stop(t).Keys; !slices.Equal(got, []baseattr.Key{floorVet}) {
		t.Errorf("keys = %v; want local-floor.vet alone", got)
	}
	j.keyRed = nil
	j.noRemoteCalls(t)
}

func TestMainVerifyGreenHeadReleasesOriginCIKeys(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	seedCIStop(t, j, "build=failure", "lint=failure")
	if j.inboxItems(t) != 1 {
		t.Fatalf("seed inbox items = %d", j.inboxItems(t))
	}
	head := j.mainHead()

	rc, out, errb := j.run("verify")

	if rc != 0 || out != head+" is green\n" {
		t.Fatalf("verify rc=%d out=%q err=%q", rc, out, errb)
	}
	stop := j.stop(t)
	if stop.Holds() || !strings.Contains(stop.ReleasedBy, head) {
		t.Errorf("stop = %+v; want it released by the head %s", stop, head)
	}
	if j.inboxItems(t) != 0 {
		t.Errorf("the fix item is still in the inbox")
	}
	j.noRemoteCalls(t)
}

func TestMainVerifyGreenHeadReleasesOnlyKeysGreenAtHead(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	seedKeyStop(t, j, j.mainHead(), keyA, keyB)
	j.keyRed = []baseattr.Key{keyB}

	rc, _, errb := j.run("verify")

	if rc != 0 {
		t.Fatalf("verify rc=%d err=%q", rc, errb)
	}
	if got := j.stop(t); !got.Holds() || !slices.Equal(got.Keys, []baseattr.Key{keyB}) {
		t.Errorf("stop = %+v; want p.B to stay and p.A to leave", got)
	}
	if len(j.keyRuns) != 1 || !slices.Equal(j.keyRuns[0], []baseattr.Key{keyA, keyB}) {
		t.Errorf("key runs = %v; want one run of both package keys", j.keyRuns)
	}
}

func TestMainVerifyOfANonHeadTipLeavesTheStop(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "cover-changed", testFailOutput)
	j.branch(t, "cl/side", "docs: side", "side.md", "s\n")
	side := strings.TrimSpace(j.work.Git("rev-parse", "cl/side"))
	seedCIStop(t, j, "build=failure")
	before := j.stopBytes()

	rc, out, errb := j.run("verify", "--tip", side)

	if rc != exitRefused || out != side+" tier cover-changed red\n" {
		t.Fatalf("verify rc=%d out=%q err=%q", rc, out, errb)
	}
	if after := j.stopBytes(); after != before {
		t.Errorf("a side tip changed the stop:\n%s\n%s", before, after)
	}
	if _, err := os.Stat(integration.VerdictPath(filepath.Join(j.evolveDir(), "local-ci"), side)); err != nil {
		t.Errorf("the record of the side tip is missing: %v", err)
	}
}

func TestMainVerifyRefusesAtGitHubAndOnAnUnreadablePolicyAndAwayFromThePlane(t *testing.T) {
	t.Parallel()
	t.Run("github", func(t *testing.T) {
		t.Parallel()
		j := newLocalJourney(t, "")
		floor := &scriptedFloor{}
		j.env.Run = floor.run

		rc, _, errb := j.run("verify")

		if rc != exitRefused || !strings.Contains(errb, "github") || floor.ran() != 0 || j.stopBytes() != "" {
			t.Errorf("rc=%d err=%q ran=%d; want exit %d, a github message and no tier", rc, errb, floor.ran(), exitRefused)
		}
		j.noRemoteCalls(t)
	})
	t.Run("unreadable policy", func(t *testing.T) {
		t.Parallel()
		j, floor := stepJourney(t, "", "")
		if err := os.WriteFile(filepath.Join(j.evolveDir(), "policy.json"), []byte("{broken"), 0o644); err != nil {
			t.Fatal(err)
		}

		rc, _, errb := j.run("verify")

		if rc != exitIO || floor.ran() != 0 || j.stopBytes() != "" {
			t.Errorf("rc=%d err=%q ran=%d; want exit %d and no tier", rc, errb, floor.ran(), exitIO)
		}
	})
	t.Run("not the plane", func(t *testing.T) {
		t.Parallel()
		j, floor := stepJourney(t, "", "")
		seedCIStop(t, j, "build=failure")
		before := j.stopBytes()
		side := filepath.Join(t.TempDir(), "side")
		j.work.Git("worktree", "add", "-q", "-b", "cl/away", side, "main")

		rc, _, errb := j.run("verify", "--project-root", side)

		if rc != exitIO || !strings.Contains(errb, "--project-root") || floor.ran() != 0 || j.stopBytes() != before {
			t.Errorf("rc=%d err=%q ran=%d; want exit %d naming --project-root, no tier and the stop unchanged", rc, errb, floor.ran(), exitIO)
		}
	})
}

func TestIntegrationRerunRefusesAwayFromThePlane(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "", "")
	seedCIStop(t, j, "build=failure")
	before := j.stopBytes()
	side := filepath.Join(t.TempDir(), "side")
	j.work.Git("worktree", "add", "-q", "-b", "cl/away", side, "main")

	rc, _, errb := j.run("rerun", "--project-root", side)

	if rc != exitIO || !strings.Contains(errb, "--project-root") || floor.ran() != 0 || j.stopBytes() != before {
		t.Errorf("rc=%d err=%q ran=%d; want exit %d naming --project-root, no tier and the stop unchanged", rc, errb, floor.ran(), exitIO)
	}
}

func TestMainStateStepReleasesNoPackageKeyOnAKeyRunError(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	seedCIStop(t, j, "build=failure")
	seedKeyStop(t, j, oldGitHubMain, floorVet, keyA)
	j.keyErr = context.DeadlineExceeded

	rc, _, errb := j.run("verify")

	if rc != exitIO || !strings.Contains(errb, "main state") || !strings.Contains(errb, "package keys") {
		t.Fatalf("verify rc=%d err=%q; want exit %d naming the main state and the package keys (D32, D13)", rc, errb, exitIO)
	}
	if got := j.stop(t); !got.Holds() || !slices.Equal(got.Keys, []baseattr.Key{keyA}) {
		t.Errorf("stop = %+v; want the CI and floor keys released and p.A kept", got)
	}
}

func TestMainVerifyRefusesARedRecordWithAnEmptyRedListWithExitTwo(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "", "")
	head := j.mainHead()
	record := `{"schema":"evolve.local-ci/1","commit":"` + head + `","profile":"batch","verdict":"red","red":[],"tiers":[{"name":"repo-contract","green":false,"seconds":1}],"finished_at":"2026-12-01T00:00:00Z"}`
	dir := filepath.Join(j.evolveDir(), "local-ci")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(dir, head), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	seedCIStop(t, j, "build=failure")
	before := j.stopBytes()

	rc, _, errb := j.run("verify")

	if rc != exitIO || !strings.Contains(errb, "not a sound") {
		t.Errorf("verify rc=%d err=%q; want exit %d naming the unsound record", rc, errb, exitIO)
	}
	if floor.ran() != 0 || j.stopBytes() != before {
		t.Errorf("ran=%d; the stop changed=%v; want no tier run and the stop unchanged", floor.ran(), j.stopBytes() != before)
	}
}

func TestMainStateStepRefusesARecordThatDoesNotCoverThePack(t *testing.T) {
	t.Parallel()
	for name, seed := range map[string]func(t *testing.T, j *localJourney, head string){
		"absent": func(*testing.T, *localJourney, string) {},
		"partial": func(t *testing.T, j *localJourney, head string) {
			ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
			rec := integration.VerdictRecord{Schema: integration.LocalCISchema, Profile: integration.LocalCIProfile, Commit: head, Verdict: integration.Green, Tiers: []integration.TierResult{{Name: "repo-contract", Green: true}}}
			raw, err := json.Marshal(rec)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(j.evolveDir(), "local-ci"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(integration.VerdictPath(filepath.Join(j.evolveDir(), "local-ci"), head), raw, 0o644); err != nil {
				t.Fatal(err)
			}
			if _, coverage, err := ci.Read(head); err != nil || coverage != integration.Partial {
				t.Fatalf("seed coverage = %v, %v; want partial", coverage, err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, floor := stepJourney(t, "", "")
			head := j.mainHead()
			seed(t, j, head)
			seedCIStop(t, j, "build=failure")
			before := j.stopBytes()

			err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard)

			if err == nil {
				t.Error("the step accepted a record that does not cover the pack")
			}
			if j.stopBytes() != before || floor.ran() != 0 {
				t.Errorf("the stop changed=%v, tiers run=%d; want the stop untouched and no tier run", j.stopBytes() != before, floor.ran())
			}
		})
	}
}

func TestMainStateStepEmitsTheFloorCodeOnlyWhenNoStopHeldBefore(t *testing.T) {
	t.Parallel()
	t.Run("a stop held before", func(t *testing.T) {
		t.Parallel()
		j, _ := stepJourney(t, "go vet", "vet: bad\n")
		head := j.mainHead()
		ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
		if _, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil {
			t.Fatal(err)
		}
		seedCIStop(t, j, "build=failure")

		if err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard); err != nil {
			t.Fatal(err)
		}

		if slices.Contains(j.codes(), string(core.CodeMainFloorRed)) {
			t.Errorf("signals = %v; the floor code must not fire while a stop already held", j.codes())
		}
	})
	t.Run("the second step of one red head", func(t *testing.T) {
		t.Parallel()
		j, _ := stepJourney(t, "go vet", "vet: bad\n")
		head := j.mainHead()
		ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
		if _, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil {
			t.Fatal(err)
		}

		for range 2 {
			if err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard); err != nil {
				t.Fatal(err)
			}
		}

		count := 0
		for _, code := range j.codes() {
			if code == string(core.CodeMainFloorRed) {
				count++
			}
		}
		if count != 1 {
			t.Errorf("signals = %v; want the floor code once for two steps", j.codes())
		}
	})
}

func TestMainStateStepsOfOneRecordNeverRunTheKeysAtTheSameTime(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	head := j.mainHead()
	ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
	if _, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil {
		t.Fatal(err)
	}
	seedKeyStop(t, j, head, keyA)
	var entered atomic.Int32
	firstIn, secondIn, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	j.env.KeyRun = func(string, io.Writer) selfheal.KeyRun {
		return func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error) {
			if entered.Add(1) == 1 {
				close(firstIn)
				<-release
				return nil, nil
			}
			close(secondIn)
			return nil, nil
		}
	}
	var wg sync.WaitGroup
	step := func() {
		defer wg.Done()
		if err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard); err != nil {
			t.Error(err)
		}
	}
	wg.Add(2)
	go step()
	<-firstIn
	go step()

	select {
	case <-secondIn:
		t.Error("a second step ran the keys while the first held the step lock")
	case <-time.After(500 * time.Millisecond):
	}
	close(release)
	wg.Wait()

	if got := entered.Load(); got != 1 {
		t.Errorf("key runs = %d; want 1: the second step reads the released stop and runs nothing", got)
	}
	if j.stop(t).Holds() {
		t.Error("the stop still holds after the first step proved p.A green")
	}
}

func TestIntegrationRerunGreenReleasesTheStop(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "cover-changed", testFailOutput)
	if rc, _, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("seed verify rc=%d err=%q", rc, errb)
	}
	if !j.stop(t).Holds() {
		t.Fatal("the red record must open the stop")
	}
	floor.redOn = ""

	rc, out, errb := j.run("rerun")

	head := j.mainHead()
	if rc != 0 || out != head+" tier cover-changed green\n" {
		t.Fatalf("rerun rc=%d out=%q err=%q", rc, out, errb)
	}
	if stop := j.stop(t); stop.Holds() || !strings.Contains(stop.ReleasedBy, head) {
		t.Errorf("stop = %+v; want it released by the head", stop)
	}
	rec, _, _ := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard).Read(head)
	if len(rec.Keys) != 0 {
		t.Errorf("the green record keeps the keys %v of the old red", rec.Keys)
	}
}

func TestIntegrationRerunOfAGreenRecordCallsTheStepToo(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	if rc, _, errb := j.run("verify"); rc != 0 {
		t.Fatalf("seed verify rc=%d err=%q", rc, errb)
	}
	seedCIStop(t, j, "build=failure")

	rc, out, _ := j.run("rerun")

	if rc != 0 || !strings.Contains(out, "is green") || j.stop(t).Holds() {
		t.Errorf("rerun rc=%d out=%q stop=%+v; want the green line and the stop released", rc, out, j.stop(t))
	}
}

func TestMainVerifyOfAnS1RecordWithNoKeysOpensTheFloorKey(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "", "")
	head := j.mainHead()
	record := `{"schema":"evolve.local-ci/1","commit":"` + head + `","profile":"batch","verdict":"red","red":["cover-changed"],"tiers":[{"name":"repo-contract","green":true,"seconds":1},{"name":"cover-changed","green":false,"seconds":2}],"finished_at":"2026-12-01T00:00:00Z"}`
	dir := filepath.Join(j.evolveDir(), "local-ci")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(dir, head), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}

	rc, _, errb := j.run("verify")

	if rc != exitRefused || floor.ran() != 0 {
		t.Fatalf("verify rc=%d err=%q ran=%d; want a red answer from the record and no tier run", rc, errb, floor.ran())
	}
	if got := j.stop(t).Keys; !slices.Equal(got, []baseattr.Key{{Package: core.FloorPackage, Test: "cover-changed"}}) {
		t.Errorf("keys = %v; want local-floor.cover-changed", got)
	}
}

func TestMainStateStepActsOnTheRecordOnDisk(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "go vet", "vet: bad\n")
	head := j.mainHead()
	ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
	if verdict, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil || verdict != integration.Red {
		t.Fatalf("seed = %q, %v", verdict, err)
	}
	seedCIStop(t, j, "build=failure")

	if err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard); err != nil {
		t.Fatal(err)
	}

	stop := j.stop(t)
	if !stop.Holds() || !slices.Contains(stop.Keys, floorVet) || len(stop.Keys) != 2 || stop.ReleasedBy != "" {
		t.Errorf("stop = %+v; want the CI key kept and the floor key added, with nothing released", stop)
	}
}

func TestMainVerifyExitsTwoOnAStepErrorWithAGreenRecord(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("a root user ignores directory modes")
	}
	j, _ := stepJourney(t, "", "")
	head := j.mainHead()
	ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
	if _, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil {
		t.Fatal(err)
	}
	seedCIStop(t, j, "build=failure")
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "main-state.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(j.evolveDir(), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(j.evolveDir(), 0o755) })

	rc, _, errb := j.run("verify")

	if rc != exitIO || !strings.Contains(errb, "main state") {
		t.Errorf("verify rc=%d err=%q; want exit %d naming the main state", rc, errb, exitIO)
	}
}

func TestMainStateStepRefusesWhenItCannotDecideTheStop(t *testing.T) {
	t.Parallel()
	writeRecord := func(t *testing.T, j *localJourney, head, body string) {
		t.Helper()
		dir := filepath.Join(j.evolveDir(), "local-ci")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(integration.VerdictPath(dir, head), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		policy string
		setup  func(t *testing.T, j *localJourney, head string)
		want   error
	}{
		"unreadable policy": {localPolicy, func(t *testing.T, j *localJourney, _ string) {
			if err := os.WriteFile(filepath.Join(j.evolveDir(), "policy.json"), []byte("{broken"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, nil},
		"github main source": {"", func(*testing.T, *localJourney, string) {}, errMainStateNotLocal},
		"unreadable head": {localPolicy, func(_ *testing.T, j *localJourney, _ string) {
			j.env.Git = func(context.Context, string, string, ...string) (string, error) { return "", io.ErrUnexpectedEOF }
		}, nil},
		"unsound record": {localPolicy, func(t *testing.T, j *localJourney, head string) {
			writeRecord(t, j, head, "{broken")
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := newLocalJourney(t, tc.policy)
			floor := &scriptedFloor{}
			j.env.Run = floor.run
			head := j.mainHead()
			seedCIStop(t, j, "build=failure")
			before := j.stopBytes()
			tc.setup(t, j, head)

			err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard)

			if err == nil {
				t.Errorf("the step decided the stop although %s", name)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want it to wrap %v", err, tc.want)
			}
			if j.stopBytes() != before || floor.ran() != 0 {
				t.Errorf("the stop changed=%v, tiers run=%d; want the stop untouched and no tier run", j.stopBytes() != before, floor.ran())
			}
		})
	}
}

func TestMainStateStepEscalatesAFloorRedWhoseFixItemCannotBeFiled(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "go vet", "vet: bad\n")
	head := j.mainHead()
	ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
	if _, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "inbox"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := j.env.mainState(context.Background(), j.work.Dir, head, io.Discard)

	if err == nil {
		t.Fatal("the step reported success although the fix item was not filed")
	}
	if got := j.stop(t); !got.Holds() || !slices.Equal(got.Keys, []baseattr.Key{floorVet}) {
		t.Errorf("stop = %+v; want the stop open with the floor key although the item failed", got)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.events) != 1 || j.events[0].Code != core.CodeMainFloorRed || j.events[0].Severity != signalcenter.SeverityIncident {
		t.Errorf("events = %+v; want the one floor code at incident severity", j.events)
	}
}

func TestMainVerifyRefusesAnUnreadableProjectRoot(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "", "")
	missing := filepath.Join(t.TempDir(), "missing")

	rc, _, errb := j.run("verify", "--project-root", missing)

	if rc == 0 || !strings.Contains(errb, "integration verify") || floor.ran() != 0 {
		t.Errorf("rc=%d err=%q ran=%d; want a refusal naming the verb and no tier", rc, errb, floor.ran())
	}
}

func TestMainVerifyExitsTwoWhenLocalMainCannotBeRead(t *testing.T) {
	t.Parallel()
	j, floor := stepJourney(t, "", "")
	j.env.Git = func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "rev-parse" {
			return "", io.ErrUnexpectedEOF
		}
		return integration.SysGit()(ctx, dir, stdin, args...)
	}

	rc, _, errb := j.run("verify")

	if rc != exitIO || !strings.Contains(errb, "read local main") || floor.ran() != 0 {
		t.Errorf("rc=%d err=%q ran=%d; want exit %d naming local main and no tier", rc, errb, floor.ran(), exitIO)
	}
}

func TestMainVerifyExitsTwoWhenATierCannotRun(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.env.Run = func(context.Context, string, ...string) (string, int, error) { return "", 0, io.ErrUnexpectedEOF }
	seedCIStop(t, j, "build=failure")
	before := j.stopBytes()

	rc, out, errb := j.run("verify")

	if rc != exitIO || !strings.Contains(errb, "floor tier") || out != "" || j.stopBytes() != before {
		t.Errorf("rc=%d out=%q err=%q; want exit %d naming the tier, no verdict line and the stop unchanged", rc, out, errb, exitIO)
	}
}

func TestIntegrationRerunExitsTwoWhenATierCannotRun(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "cover-changed", testFailOutput)
	if rc, _, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("seed verify rc=%d err=%q", rc, errb)
	}
	before := j.stopBytes()
	j.env.Run = func(context.Context, string, ...string) (string, int, error) { return "", 0, io.ErrUnexpectedEOF }

	rc, out, errb := j.run("rerun")

	if rc != exitIO || !strings.Contains(errb, "floor tier") || out != "" {
		t.Errorf("rerun rc=%d out=%q err=%q; want exit %d naming the tier and no verdict line", rc, out, errb, exitIO)
	}
	if !j.stop(t).Holds() || j.stopBytes() != before {
		t.Errorf("the stop changed after a tier that could not run")
	}
}

func TestIntegrationRerunExitsTwoWhenTheStepFailsAfterAGreenTier(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("a root user ignores directory modes")
	}
	j, floor := stepJourney(t, "cover-changed", testFailOutput)
	if rc, _, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("seed verify rc=%d err=%q", rc, errb)
	}
	floor.redOn = ""
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "main-state.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(j.evolveDir(), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(j.evolveDir(), 0o755) })

	rc, out, errb := j.run("rerun")

	if rc != exitIO || out != "" || !strings.Contains(errb, "main state") {
		t.Errorf("rerun rc=%d out=%q err=%q; want exit %d, no tier line and the main state error", rc, out, errb, exitIO)
	}
}

func TestIntegrationRerunOfAGreenRecordExitsTwoOnAStepError(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("a root user ignores directory modes")
	}
	j, _ := stepJourney(t, "", "")
	if rc, _, errb := j.run("verify"); rc != 0 {
		t.Fatalf("seed verify rc=%d err=%q", rc, errb)
	}
	seedCIStop(t, j, "build=failure")
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "main-state.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(j.evolveDir(), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(j.evolveDir(), 0o755) })

	rc, out, errb := j.run("rerun")

	if rc != exitIO || !strings.Contains(out, "is green; no tier ran") || !strings.Contains(errb, "main state") {
		t.Errorf("rerun rc=%d out=%q err=%q; want exit %d, the green line and the main state error", rc, out, errb, exitIO)
	}
}

func TestMainVerifyUsage(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")

	for name, args := range map[string][]string{"bad tip": {"verify", "--tip", "abc"}, "operand": {"verify", "x"}} {
		if rc, _, errb := j.run(args...); rc != exitUsage || !strings.Contains(errb, integrationVerifyUsage) {
			t.Errorf("%s: rc=%d err=%q; want exit %d and the usage", name, rc, errb, exitUsage)
		}
	}
	if rc, out, _ := j.run("verify", "--help"); rc != 0 || !strings.Contains(out, integrationVerifyUsage) {
		t.Errorf("--help rc=%d out=%q", rc, out)
	}
}
