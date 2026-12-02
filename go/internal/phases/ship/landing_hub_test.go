package ship

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var remoteGitWords = []string{"push", "fetch", "pull", "ls-remote", "remote", "origin"}

func assertNoRemoteCommand(t *testing.T, r *argvRecorder) {
	t.Helper()
	for _, a := range r.argvs() {
		for _, word := range remoteGitWords {
			for _, token := range strings.Fields(a) {
				if token == word || strings.Contains(token, "origin/") {
					t.Errorf("a remote command ran at the local source: %s", a)
				}
			}
		}
	}
}

func atLocalSource(opts *Options, plane string) {
	opts.source = policy.MainSourceLocal
	opts.ResolveMain = func(context.Context, string) (mainsource.Main, error) {
		return mainsource.Main{Source: policy.MainSourceLocal, Ref: "refs/heads/main", Name: "main", Plane: plane}, nil
	}
}

func scriptedHubLanding(t *testing.T, plane string) (*Options, *argvRecorder, *worktreeShip, *RunResult) {
	t.Helper()
	opts, r, s, res := scriptedLanding(t, false)
	if plane == "" {
		plane = opts.ProjectRoot
	}
	atLocalSource(opts, plane)
	r.on("-C "+plane+" symbolic-ref -q HEAD", scriptedCall{stdout: "refs/heads/main\n"})
	return opts, r, s, res
}

func TestLaneShipAtLocalFastForwardsPlaneWithoutPush(t *testing.T) {
	t.Parallel()
	opts, r, s, res := scriptedHubLanding(t, "")

	if err := s.land(""); err != nil {
		t.Fatalf("land: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}

	root := opts.ProjectRoot
	want := []string{
		"-C " + root + " symbolic-ref -q HEAD [capture]",
		"-C " + root + " checkout HEAD -- go/evolve [discard]",
		"-C " + root + " merge --ff-only " + pinHead + " [streams]",
	}
	if got := r.argvs(); !containsRun(got, strings.ReplaceAll(strings.Join(want, "\n"), root, "<root>")) {
		t.Errorf("argv\n got %q\nwant the plane steps in order %q", got, want)
	}
	assertNoRemoteCommand(t, r)
	merges := 0
	for _, a := range r.argvs() {
		if strings.Contains(a, "merge --ff-only") {
			merges++
		}
	}
	if merges != 1 {
		t.Errorf("%d fast-forward merges in %q, want exactly the one of the publish: the settle moves nothing", merges, r.argvs())
	}
	if in := landingIntentOf(t, opts); in.Status != landing.IntentComplete || in.CommitSHA != pinHead {
		t.Errorf("intent %+v, want the complete landing of %s", in, pinHead)
	}
	if res.CommitSHA != pinHead || !containsLog(*res, "ff-merged") {
		t.Errorf("CommitSHA=%q logs=%q, want the landed commit and the ff-merge log", res.CommitSHA, res.Logs)
	}
}

func containsRun(argvs []string, joined string) bool {
	return strings.Contains(strings.Join(argvs, "\n"), joined)
}

func TestLaneShipAtLocalFailedFastForwardIsAnErrorAndMainStays(t *testing.T) {
	t.Parallel()
	opts, r, s, res := scriptedHubLanding(t, "")
	r.on("-C "+opts.ProjectRoot+" merge --ff-only "+pinHead, scriptedCall{exit: 128})

	err := s.land("")

	se := mustShipErr(t, err)
	if se.Code != core.CodeGitFFMergeDiverged || se.Class != core.ShipClassTransient {
		t.Fatalf("error %s/%s, want a transient GIT_FF_MERGE_DIVERGED: a failed fast-forward is an error, not a WARN", se.Code, se.Class)
	}
	if in := landingIntentOf(t, opts); in.Status != landing.IntentPrepared || in.CompletedAt != "" {
		t.Errorf("intent %+v, want it prepared and not completed after a failed fast-forward", in)
	}
	if res.CommitSHA != "" {
		t.Errorf("CommitSHA = %q, want none: nothing landed", res.CommitSHA)
	}
	after := r.argvs()
	last := after[len(after)-1]
	if !strings.Contains(last, "merge --ff-only") {
		t.Errorf("last git call %q: nothing may run after the failed fast-forward", last)
	}
	assertNoRemoteCommand(t, r)
}

func TestLaneShipAtLocalRefusesAPlaneThatDoesNotHoldMain(t *testing.T) {
	t.Parallel()
	opts, r, s, _ := scriptedHubLanding(t, "")
	r.set("-C "+opts.ProjectRoot+" symbolic-ref -q HEAD", scriptedCall{stdout: "refs/heads/feature\n"})

	err := s.land("")

	mustShipErr(t, err)
	if !containsRun(r.argvs(), "-C <root> symbolic-ref -q HEAD") {
		t.Errorf("argv %q: the HEAD of the plane was never read", r.argvs())
	}
	for _, a := range r.argvs() {
		if strings.Contains(a, "merge --ff-only") {
			t.Errorf("%s ran in a plane whose HEAD is not main", a)
		}
	}
}

func TestLaneShipAtLocalSkipsTheCatchUpAndComparesWithMain(t *testing.T) {
	t.Parallel()
	_, r, s, _ := scriptedHubLanding(t, "")

	s.catchUpMain()

	if got := r.argvs(); len(got) != 0 {
		t.Errorf("git calls %q: at local there is nothing to catch up with", got)
	}
}

func TestLocalSourceReadersCompareWithRefsHeadsMain(t *testing.T) {
	t.Parallel()
	opts, r, s, _ := scriptedHubLanding(t, "")
	r.on("rev-list refs/heads/main.."+pinCycleBranch, scriptedCall{})

	if err := s.requireLaneOnOrigin(); err != nil {
		t.Fatalf("requireLaneOnOrigin: %v", err)
	}
	if got := r.argvs(); len(got) != 1 || !strings.HasPrefix(got[0], "rev-list refs/heads/main.."+pinCycleBranch) {
		t.Errorf("argv %q, want one rev-list against refs/heads/main", got)
	}

	r2 := newArgvRecorder(opts)
	r2.on("symbolic-ref --short HEAD", scriptedCall{stdout: "main\n"})
	r2.on("merge-base --is-ancestor "+pinHead+" HEAD", scriptedCall{exit: 1})
	r2.on("merge-base --is-ancestor "+pinHead+" refs/heads/main", scriptedCall{exit: 0})
	if !isLanded(context.Background(), opts, pinHead) {
		t.Error("isLanded = false, want true: refs/heads/main holds the commit")
	}
	assertNoRemoteCommand(t, r2)
}

func TestLocalSourceResumeAdmitsAgainstMainWithNoFetch(t *testing.T) {
	t.Parallel()
	_, r, s, _ := scriptedHubLanding(t, "")
	r.on("rev-parse "+pinHead+"^{tree}", scriptedCall{stdout: pinTree + "\n"})
	r.on("rev-parse refs/heads/main", scriptedCall{stdout: pinOriginRef + "\n"})
	r.on("merge-base --is-ancestor "+pinHead+" "+pinOriginRef, scriptedCall{exit: 1})
	r.on("merge-base --is-ancestor "+pinOriginRef+" "+pinHead, scriptedCall{exit: 0})
	r.on("merge-base --is-ancestor main "+pinHead, scriptedCall{exit: 0})
	in := landing.Intent{Cycle: 7, RunID: "run-7", CommitSHA: pinHead, CommitTree: pinTree, Branch: "main"}
	w := landing.Witness{Cycle: 7, RunID: "run-7", Journaled: true, AuditPassed: true, LaneTip: pinHead,
		AuditArtifactSHA256: "audit-sha", AuditedTree: pinTree}
	in.AuditArtifactSHA256, in.AuditedTree, in.LaneTree = "audit-sha", pinTree, pinLaneTree

	verdict := s.resumeVerdict(in, w)

	if verdict.Declined != "" || verdict.OnOrigin {
		t.Errorf("verdict %+v, want a landing that resumes at its publish", verdict)
	}
	assertNoRemoteCommand(t, r)
}

func TestLocalMainFastForwardWaitsForTheShipLockOfThePlane(t *testing.T) {
	t.Parallel()
	plane := t.TempDir()
	opts, _, s, res := scriptedHubLanding(t, plane)
	opts.shipLock = nil
	hold, err := flock.Lock(flock.ShipLockPath(plane))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.land("") }()

	select {
	case err := <-done:
		hold()
		t.Fatalf("the landing finished while the ship lock of the plane was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	hold()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("land after the release: %v\n%s", err, strings.Join(res.Logs, "\n"))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the landing never resumed after the plane lock was released")
	}
}

func TestHubLandingTakesTheShipLockOfThePlaneOnlyWhenTheRootIsNotThePlane(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		otherPlane bool
		wantLocks  int
	}{"root is the plane": {false, 0}, "root is not the plane": {true, 1}} {
		plane := ""
		if c.otherPlane {
			plane = t.TempDir()
		}
		opts, _, s, res := scriptedHubLanding(t, plane)
		if plane == "" {
			plane = opts.ProjectRoot
		}
		var locked []string
		opts.shipLock = func(path string) (func(), error) {
			locked = append(locked, path)
			return func() {}, nil
		}

		if err := s.land(""); err != nil {
			t.Fatalf("%s: land: %v\n%s", name, err, strings.Join(res.Logs, "\n"))
		}

		if len(locked) != c.wantLocks || (c.wantLocks == 1 && locked[0] != flock.ShipLockPath(plane)) {
			t.Errorf("%s: locks %v, want %d on %s", name, locked, c.wantLocks, flock.ShipLockPath(plane))
		}
	}
}

func TestHubLandingFailsWhenThePlaneCannotBeResolved(t *testing.T) {
	t.Parallel()
	opts, r, s, _ := scriptedHubLanding(t, "")
	resolved := 0
	opts.ResolveMain = func(context.Context, string) (mainsource.Main, error) {
		resolved++
		return mainsource.Main{}, mainsource.ErrNoPlane
	}

	err := s.land("")

	mustShipErr(t, err)
	if resolved == 0 {
		t.Error("the plane was never asked for")
	}
	for _, a := range r.argvs() {
		if strings.Contains(a, "merge --ff-only") || strings.Contains(a, "symbolic-ref -q") {
			t.Errorf("%s ran with no plane", a)
		}
	}
}

func TestTrivialShipAtLocalStaysRefused(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassTrivial)
	opts.source = policy.MainSourceLocal
	r := newArgvRecorder(opts)

	err := atomicShip(context.Background(), opts, &RunResult{})

	if !errors.Is(err, ErrTrivialAtLocalSource) || errors.Is(err, ErrLanesNeedSliceS3) {
		t.Errorf("err = %v, want ErrTrivialAtLocalSource and not ErrLanesNeedSliceS3", err)
	}
	if got := r.argvs(); len(got) != 0 {
		t.Errorf("git calls before the refusal: %v", got)
	}
	cycle, _, _ := pinOptions(t, ClassCycle)
	cycle.source = policy.MainSourceLocal
	if err := cycle.refusesLaneAtLocalSource(); !errors.Is(err, ErrLanesNeedSliceS3) || errors.Is(err, ErrTrivialAtLocalSource) {
		t.Errorf("cycle err = %v, want ErrLanesNeedSliceS3 only", err)
	}
}

func TestRequireLaneOnOriginWarnsAndPassesWhenThereIsNoMainToCompareWith(t *testing.T) {
	t.Parallel()
	_, r, s, res := scriptedHubLanding(t, "")
	r.on("rev-list refs/heads/main.."+pinCycleBranch, scriptedCall{exit: 128})

	err := s.requireLaneOnOrigin()

	if err != nil {
		t.Fatalf("requireLaneOnOrigin = %v, want nil: with no main to compare there is nothing to commit", err)
	}
	if !containsLog(*res, "no refs/heads/main to compare the lane with") {
		t.Errorf("logs %q: the missing main was not warned about", res.Logs)
	}
}

func TestRequireLaneOnOriginRefusesALaneCommitWhoseLandingIsNotComplete(t *testing.T) {
	t.Parallel()
	opts, r, s, _ := scriptedHubLanding(t, "")
	mustWrite(t, shipJournalPath(opts.ProjectRoot), `{"sha":"`+pinHead+`","class":"cycle","ts":"2026-09-14T00:00:00Z","cycle":7}`+"\n")
	r.on("rev-list refs/heads/main.."+pinCycleBranch, scriptedCall{stdout: pinHead + "\n"})

	err := s.requireLaneOnOrigin()

	se := mustShipErr(t, err)
	if se.Code != core.CodeGitLaneNotOnOrigin {
		t.Errorf("code = %s, want %s", se.Code, core.CodeGitLaneNotOnOrigin)
	}
	if !strings.Contains(se.Message, "holds 1 journaled lane commit(s)") || !strings.Contains(se.Message, pinHead) {
		t.Errorf("message %q: want the stranded count and the newest commit %s", se.Message, pinHead)
	}
}
