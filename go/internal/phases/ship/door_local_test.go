package ship

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/registry"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
)

type localDoorHub struct {
	origin *gittest.Repo
	bare   *gittest.Repo
	plane  string
	unit   string
}

func newLocalDoorHub(t *testing.T, declare string) localDoorHub {
	t.Helper()
	seed := gittest.Fixture(t)
	seed.Write(".evolve/policy.json", "{}")
	seed.Write("base.txt", "base\n")
	seed.Git("add", ".")
	seed.Git("commit", "-q", "-m", "base")
	root := t.TempDir()
	origin := seed.CloneBare(seed.Dir, filepath.Join(root, "origin.git"))
	bare := seed.CloneBare(seed.Dir, filepath.Join(root, ".repo.git"))
	bare.Git("remote", "set-url", "origin", origin.Dir)
	plane, unit := filepath.Join(root, "runtime"), filepath.Join(root, "console")
	bare.Git("worktree", "add", "-q", plane, "main")
	bare.Git("worktree", "add", "-q", "-b", "cl/unit", unit, "main")
	if declare != "" {
		bare.Git("config", "--local", "evolve.mainSource", declare)
	}
	return localDoorHub{origin: origin, bare: bare, plane: plane, unit: unit}
}

func (h localDoorHub) refs() string {
	return h.origin.Git("for-each-ref") + "|" + h.bare.Git("rev-parse", "refs/heads/main")
}

type doorRunner struct {
	mu    sync.Mutex
	calls [][]string
}

func (r *doorRunner) run(_ context.Context, name, _ string, args, _ []string, _ io.Reader, _, _ io.Writer) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, append([]string{name}, args...))
	return 0, nil
}

func TestEveryShipDoorAtLocalRefusesBeforeAnyGitCallOfTheShip(t *testing.T) {
	t.Parallel()
	h := newLocalDoorHub(t, "local")
	before := h.refs()

	runDoor := func(opts Options) (error, *doorRunner) {
		rec := &doorRunner{}
		opts.Runner = rec.run
		opts.ProjectRoot = h.unit
		opts.CommitMessage = "feat: a door"
		opts.Stdout, opts.Stderr = io.Discard, io.Discard
		_, err := Run(context.Background(), opts)
		return err, rec
	}
	cases := map[string]struct {
		opts Options
		want error
	}{
		"cycle class, no source from the door":     {Options{Class: ClassCycle}, ErrLanesNeedSliceS3},
		"trivial class, no source":                 {Options{Class: ClassTrivial}, ErrTrivialAtLocalSource},
		"push-only manual":                         {Options{Class: ClassManual, PushOnly: true}, ErrPushOnlyAtLocalSource},
		"push-only release":                        {Options{Class: ClassRelease, PushOnly: true}, ErrPushOnlyAtLocalSource},
		"push-only cycle":                          {Options{Class: ClassCycle, PushOnly: true}, ErrPushOnlyAtLocalSource},
		"push-only with a class that is not valid": {Options{Class: Class("nope"), PushOnly: true}, ErrPushOnlyAtLocalSource},
		"push-only manual that read local":         {Options{Class: ClassManual, PushOnly: true, MainSource: "local"}, ErrPushOnlyAtLocalSource},
	}
	for name, tc := range cases {
		err, rec := runDoor(tc.opts)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v; want %v", name, err, tc.want)
		}
		if len(rec.calls) != 0 {
			t.Errorf("%s: the ship ran git commands before the refusal: %v", name, rec.calls)
		}
	}

	rec := &doorRunner{}
	phaseResp, phaseErr := New(Config{Runner: rec.run}).Run(context.Background(), core.PhaseRequest{ProjectRoot: h.unit, Cycle: 1})
	factory, ok := registry.For(string(core.PhaseShip))
	if !ok {
		t.Fatal("the registry has no ship factory")
	}
	registryErr := error(nil)
	if runner := factory(core.PhaseRequest{ProjectRoot: h.unit}); runner != nil {
		_, registryErr = runner.Run(context.Background(), core.PhaseRequest{ProjectRoot: h.unit, Cycle: 1})
	}
	if !errors.Is(phaseErr, ErrLanesNeedSliceS3) || phaseResp.Verdict == core.VerdictPASS || len(rec.calls) != 0 {
		t.Errorf("(*Phase).Run: err = %v, git calls = %v; want ErrLanesNeedSliceS3 and no call", phaseErr, rec.calls)
	}
	if !errors.Is(registryErr, ErrLanesNeedSliceS3) {
		t.Errorf("registry factory: err = %v; want ErrLanesNeedSliceS3, so a door that forgets the source cannot push", registryErr)
	}
	if after := h.refs(); after != before {
		t.Errorf("refs moved:\nbefore %s\nafter  %s", before, after)
	}
}

func TestAPreparedCycleIntentIsNeverResumedAtTheLocalSource(t *testing.T) {
	t.Parallel()
	h := newLocalDoorHub(t, "local")
	laneTree := t.TempDir()
	opts := Options{Class: ClassCycle, CommitMessage: "feat: a lane", ProjectRoot: h.unit, CycleID: 7, ActiveWorktree: laneTree}
	intent := landing.Intent{Cycle: 7, RunID: "run-7", CommitSHA: "abc", Branch: "cl/unit", Status: landing.IntentPrepared}
	if err := writeLandingIntent(&opts, intent); err != nil {
		t.Fatal(err)
	}
	rec := &doorRunner{}
	opts.Runner = rec.run
	opts.Stdout, opts.Stderr = io.Discard, io.Discard

	_, err := Run(context.Background(), opts)

	if !errors.Is(err, ErrLanesNeedSliceS3) {
		t.Errorf("err = %v; want ErrLanesNeedSliceS3 before any resume", err)
	}
	if len(rec.calls) != 0 {
		t.Errorf("the ship ran git commands for a refused resume: %v", rec.calls)
	}
	got, found, readErr := landing.ReadIntent(intentPath(&opts, 7))
	if readErr != nil || !found || got.Status != landing.IntentPrepared {
		t.Errorf("intent = %+v found=%v err=%v; want it still prepared", got, found, readErr)
	}
}

func TestShipRefusesWhenTheMainSourceChangedSinceTheCycleStart(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ declared, read string }{
		"the cycle read github, the hub says local": {"local", "github"},
		"the cycle read local, the hub says github": {"github", "local"},
	} {
		h := newLocalDoorHub(t, tc.declared)
		rec := &doorRunner{}

		_, err := Run(context.Background(), Options{Class: ClassManual, CommitMessage: "feat: x", ProjectRoot: h.unit, MainSource: tc.read, Runner: rec.run, Stdout: io.Discard, Stderr: io.Discard})

		if !errors.Is(err, ErrMainSourceChanged) || len(rec.calls) != 0 {
			t.Errorf("%s: err = %v, git calls = %v; want ErrMainSourceChanged and no call", name, err, rec.calls)
		}
	}
}

func TestShipRefusesWhenTheMainSourceDoesNotResolve(t *testing.T) {
	t.Parallel()
	h := newLocalDoorHub(t, "origin")
	rec := &doorRunner{}

	_, err := Run(context.Background(), Options{Class: ClassManual, CommitMessage: "feat: x", ProjectRoot: h.unit, Runner: rec.run, Stdout: io.Discard, Stderr: io.Discard})

	if err == nil || errors.Is(err, ErrMainSourceChanged) || len(rec.calls) != 0 {
		t.Fatalf("err = %v, git calls = %v; want the resolve error and no call", err, rec.calls)
	}
}
