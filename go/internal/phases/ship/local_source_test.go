package ship

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func shipDirectAt(t *testing.T, class Class, source string) (*argvRecorder, *RunResult, error) {
	t.Helper()
	opts, _, _ := pinOptions(t, class)
	opts.source = source
	r := newArgvRecorder(opts)
	scriptGreenPost(r)
	r.on("diff --cached --quiet", scriptedCall{exit: 1})
	res := &RunResult{}
	err := shipDirect(context.Background(), opts, res, "cl/unit")
	return r, res, err
}

func writeLocalPolicy(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, ".evolve", "policy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"integration":{"main_source":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pushCalls(r *argvRecorder) []string {
	var pushes []string
	for _, argv := range r.argvs() {
		if strings.HasPrefix(argv, "push ") {
			pushes = append(pushes, argv)
		}
	}
	return pushes
}

func TestShipManualAtLocalSourceCommitsWithoutPush(t *testing.T) {
	t.Parallel()
	r, res, err := shipDirectAt(t, ClassManual, policy.MainSourceLocal)

	if err != nil {
		t.Fatalf("shipDirect: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}
	if n := gitCalls(r, "commit "); n != 1 {
		t.Errorf("the ship made %d commits, want 1: %v", n, r.argvs())
	}
	if pushes := pushCalls(r); len(pushes) != 0 {
		t.Errorf("the ship pushed at the local source: %v", pushes)
	}
	logs := strings.Join(res.Logs, "\n")
	if !strings.Contains(logs, "committed to cl/unit") || !strings.Contains(logs, "pushes nothing") || strings.Contains(logs, "pushed to origin") {
		t.Errorf("logs = %q, want the commit and the statement that nothing was pushed", logs)
	}
}

func TestShipReleaseAtLocalSourceStillPushesTheBranch(t *testing.T) {
	t.Parallel()
	r, res, err := shipDirectAt(t, ClassRelease, policy.MainSourceLocal)

	if err != nil {
		t.Fatalf("shipDirect: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}
	if pushes := pushCalls(r); len(pushes) != 1 || !strings.Contains(pushes[0], "push origin cl/unit") {
		t.Errorf("pushes = %v, want one push of the branch by a release-class ship at the local source", pushes)
	}
	if !strings.Contains(strings.Join(res.Logs, "\n"), "pushed to origin/cl/unit") {
		t.Errorf("logs lack the push: %v", res.Logs)
	}
}

func TestKeepsBranchLocalOnlyForAManualShipAtTheLocalSource(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		class  Class
		source string
		want   bool
	}{
		{ClassManual, policy.MainSourceLocal, true},
		{ClassManual, policy.MainSourceGitHub, false},
		{ClassRelease, policy.MainSourceLocal, false},
		{ClassCycle, policy.MainSourceLocal, false},
		{ClassTrivial, policy.MainSourceLocal, false},
	} {
		if got := (&Options{Class: c.class, source: c.source}).keepsBranchLocal(); got != c.want {
			t.Errorf("class %q at source %q: keepsBranchLocal = %v, want %v", c.class, c.source, got, c.want)
		}
	}
}

func TestShipManualAtGitHubSourceStillPushesTheBranch(t *testing.T) {
	t.Parallel()
	for _, source := range []string{policy.MainSourceGitHub} {
		r, res, err := shipDirectAt(t, ClassManual, source)

		if err != nil {
			t.Fatalf("source %q: shipDirect: %v", source, err)
		}
		if pushes := pushCalls(r); len(pushes) != 1 || !strings.Contains(pushes[0], "push origin cl/unit") {
			t.Errorf("source %q: pushes = %v, want one push of the branch", source, pushes)
		}
		if !strings.Contains(strings.Join(res.Logs, "\n"), "pushed to origin/cl/unit") {
			t.Errorf("source %q: logs lack the push", source)
		}
	}
}

func TestShipTrivialClassAtLocalSourceRefusesBeforeCommitAndPush(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassTrivial)
	opts.source = policy.MainSourceLocal
	r := newArgvRecorder(opts)

	err := atomicShip(context.Background(), opts, &RunResult{})

	if !errors.Is(err, ErrTrivialAtLocalSource) {
		t.Errorf("err = %v, want ErrTrivialAtLocalSource", err)
	}
	if got := r.argvs(); len(got) != 0 {
		t.Errorf("git calls before the refusal: %v", got)
	}
}

func TestShipCycleClassAtLocalSourceIsNotRefused(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassCycle)
	opts.source = policy.MainSourceLocal

	if err := opts.refusesLaneAtLocalSource(); err != nil {
		t.Errorf("err = %v, want nil: a cycle lands through the hub target at local", err)
	}
}

func TestAtomicShipRefusesADetachedHeadAndAFailedBranchRead(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassManual)
	r := newArgvRecorder(opts)
	errBoom := errors.New("boom")
	r.on("symbolic-ref --short HEAD", scriptedCall{exit: 1}, scriptedCall{err: errBoom})

	detached := atomicShip(context.Background(), opts, &RunResult{})
	failed := atomicShip(context.Background(), opts, &RunResult{})

	if se, ok := core.AsShipError(detached); !ok || se.Code != core.CodeGitDetachedHead {
		t.Errorf("detached = %v, want the detached HEAD refusal", detached)
	}
	if !errors.Is(failed, errBoom) {
		t.Errorf("failed = %v, want the symbolic-ref failure", failed)
	}
}

func TestValidateRefusesAnIncompleteRequest(t *testing.T) {
	t.Parallel()
	cases := map[string]Options{
		"no message": {Class: ClassManual, ProjectRoot: "/x"},
		"bad class":  {Class: Class("nope"), CommitMessage: "m", ProjectRoot: "/x"},
		"no root":    {Class: ClassManual, CommitMessage: "m"},
	}
	for name, opts := range cases {
		if err := opts.validate(); err == nil {
			t.Errorf("%s: validate accepted the request", name)
		}
	}
	ok := Options{Class: ClassManual, CommitMessage: "m", ProjectRoot: "/x"}
	if err := ok.validate(); err != nil {
		t.Errorf("a complete request must pass validate: %v", err)
	}
}

func TestValidateRunsNoGitAndResolvesNothing(t *testing.T) {
	t.Parallel()
	resolved := 0
	opts := Options{Class: ClassCycle, CommitMessage: "m", ProjectRoot: "/x", ResolveMain: func(context.Context, string) (mainsource.Main, error) {
		resolved++
		return mainsource.Main{Source: policy.MainSourceLocal}, nil
	}}

	if err := opts.validate(); err != nil || resolved != 0 || opts.source != "" {
		t.Fatalf("validate = %v, resolves = %d, source = %q; want a pure check", err, resolved, opts.source)
	}
}

func TestRunResolvesTheMainSourceOnceThroughTheInjectedPort(t *testing.T) {
	t.Parallel()
	var roots []string
	opts, _, _ := pinOptions(t, ClassCycle)
	opts.ResolveMain = MainResolver(func(_ context.Context, root string) (mainsource.Main, error) {
		roots = append(roots, root)
		return mainsource.Main{Source: policy.MainSourceLocal}, nil
	})
	r := newArgvRecorder(opts)

	_, err := Run(context.Background(), *opts)

	if errors.Is(err, ErrLanesNeedSliceS3) || len(roots) != 1 || roots[0] != opts.ProjectRoot {
		t.Fatalf("err = %v, resolves = %v; want one resolve of %s and no lane refusal", err, roots, opts.ProjectRoot)
	}
	for _, argv := range r.argvs() {
		if slices.Contains(strings.Fields(argv), "push") {
			t.Errorf("a push at local: %v", argv)
		}
	}
}

func TestRunStopsOnAFailingMainResolverAndNamesIt(t *testing.T) {
	t.Parallel()
	boom := errors.New("resolver down")
	opts, _, _ := pinOptions(t, ClassManual)
	opts.ResolveMain = func(context.Context, string) (mainsource.Main, error) { return mainsource.Main{}, boom }

	_, err := Run(context.Background(), *opts)

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v; want the resolver error wrapped", err)
	}
}

func TestPhaseCarriesTheMainResolverAndTheCycleSourceIntoTheShipOptions(t *testing.T) {
	t.Parallel()
	called := false
	resolve := func(context.Context, string) (mainsource.Main, error) {
		called = true
		return mainsource.Main{Source: policy.MainSourceGitHub}, nil
	}

	opts := New(Config{MainSource: policy.MainSourceLocal, ResolveMain: resolve}).shipOptions(core.PhaseRequest{ProjectRoot: "/x"}, "m")

	if opts.MainSource != policy.MainSourceLocal {
		t.Errorf("shipOptions.MainSource = %q; want the source the cycle read (invariant I8)", opts.MainSource)
	}
	if opts.ResolveMain == nil {
		t.Fatal("shipOptions dropped the resolver port")
	}
	_, _ = opts.ResolveMain(context.Background(), "/x")
	if !called {
		t.Error("shipOptions.ResolveMain is not the injected port")
	}
}

func TestPhaseRunRefusesWhenTheCycleSourceDiffersFromTheHubSource(t *testing.T) {
	t.Parallel()
	h := newLocalDoorHub(t, "local")
	rec := &doorRunner{}

	_, err := New(Config{Runner: rec.run, MainSource: policy.MainSourceGitHub}).Run(context.Background(), core.PhaseRequest{ProjectRoot: h.unit, Cycle: 1})

	if !errors.Is(err, ErrMainSourceChanged) || len(rec.calls) != 0 {
		t.Fatalf("err = %v, git calls = %v; want ErrMainSourceChanged and no call", err, rec.calls)
	}
}

func TestRunRefusesATrivialShipAtLocalSourceBeforeAnyGitCall(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassTrivial)
	writeLocalPolicy(t, opts.ProjectRoot)
	opts.MainSource = policy.MainSourceLocal
	r := newArgvRecorder(opts)

	_, err := Run(context.Background(), *opts)

	if !errors.Is(err, ErrTrivialAtLocalSource) {
		t.Fatalf("Run err = %v, want ErrTrivialAtLocalSource", err)
	}
	if len(r.argvs()) != 0 {
		t.Errorf("git calls before the refusal: %v", r.argvs())
	}
}

func TestShipReleaseClassAtLocalSourceIsNotRefused(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassRelease)
	opts.source = policy.MainSourceLocal

	if err := opts.refusesLaneAtLocalSource(); err != nil {
		t.Fatalf("release refused: %v", err)
	}
}

func TestShipNonManualClassAtGitHubSourceIsNotRefused(t *testing.T) {
	t.Parallel()
	for _, class := range []Class{ClassCycle, ClassTrivial} {
		opts, _, _ := pinOptions(t, class)
		opts.source = policy.MainSourceGitHub

		if err := opts.refusesLaneAtLocalSource(); err != nil {
			t.Fatalf("the source github must not refuse the class %q: %v", class, err)
		}
	}
}
