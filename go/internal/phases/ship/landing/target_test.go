package landing

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/shiperr"
)

const testPlane = "/hub/plane"

type lockLog struct {
	events []string
	fail   error
}

func (k *lockLog) lock(plane string) (func(), error) {
	if k.fail != nil {
		return nil, k.fail
	}
	k.events = append(k.events, "lock "+plane)
	return func() { k.events = append(k.events, "unlock "+plane) }, nil
}

func hubLanding(f *fakeGit, k *lockLog, planeErr error) *Landing {
	l, _ := newLanding(f)
	f.on("-C "+testPlane+" symbolic-ref -q HEAD", scripted{stdout: "refs/heads/main\n"})
	return l.Targeting(HubTarget{
		Plane: func(context.Context) (string, error) { return testPlane, planeErr },
		Lock:  k.lock,
	})
}

func hubIntegration() Integration {
	in := integration(false)
	in.Log = func(string) {}
	return in
}

func assertNoRemoteCall(t *testing.T, f *fakeGit) {
	t.Helper()
	for _, call := range f.calls {
		for _, token := range strings.Fields(call) {
			if token == "push" || token == "fetch" || token == "origin" || strings.HasPrefix(token, "origin/") {
				t.Errorf("a remote call at the hub target: %s", call)
			}
		}
	}
}

func TestHubTarget_PublishFastForwardsThePlaneUnderItsLockWithNoRemoteCall(t *testing.T) {
	f := newFakeGit()
	k := &lockLog{}
	l := hubLanding(f, k, nil)
	var logs []string
	in := integration(false)
	in.Log = func(s string) { logs = append(logs, s) }

	out, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead, Site: SiteWorktree}, in)

	if err != nil || out.Head != testHead {
		t.Fatalf("Publish = %+v, %v; want the landed head and no error", out, err)
	}
	want := []string{
		"-C " + testPlane + " symbolic-ref -q HEAD [capture]",
		"-C " + testPlane + " checkout HEAD -- go/evolve [discard]",
		"-C " + testPlane + " merge --ff-only " + testHead + " [streams]",
	}
	if strings.Join(f.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls\n got %q\nwant %q", f.calls, want)
	}
	if strings.Join(k.events, ",") != "lock "+testPlane+",unlock "+testPlane {
		t.Errorf("lock events %v, want the lock held around the merge and released after", k.events)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "ff-merged "+testCycleBr+" into "+testBranch) {
		t.Errorf("logs %q, want the ff-merge line", logs)
	}
	assertNoRemoteCall(t, f)
}

func TestHubTarget_PublishHoldsTheLockWhileItMerges(t *testing.T) {
	f := newFakeGit()
	f.on("-C "+testPlane+" symbolic-ref -q HEAD", scripted{stdout: "refs/heads/main\n"})
	k := &lockLog{}
	timeline := func(ctx context.Context, args []string, stdout, stderr io.Writer) (int, error) {
		k.events = append(k.events, "git "+strings.Join(args, " "))
		return f.git(ctx, args, stdout, stderr)
	}
	l := New(timeline, f.streams).Targeting(HubTarget{
		Plane: func(context.Context) (string, error) { return testPlane, nil },
		Lock:  k.lock,
	})

	_, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())

	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"lock " + testPlane,
		"git -C " + testPlane + " symbolic-ref -q HEAD",
		"git -C " + testPlane + " checkout HEAD -- go/evolve",
		"git -C " + testPlane + " merge --ff-only " + testHead,
		"unlock " + testPlane,
	}
	if strings.Join(k.events, "\n") != strings.Join(want, "\n") {
		t.Errorf("timeline\n got %q\nwant %q: the plane lock wraps every git step", k.events, want)
	}
}

func TestHubTarget_AFailedFastForwardIsATransientErrorAndNothingRunsAfter(t *testing.T) {
	f := newFakeGit()
	k := &lockLog{}
	l := hubLanding(f, k, nil)
	f.on("-C "+testPlane+" merge --ff-only "+testHead, scripted{exit: 128})

	out, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())

	wantShipError(t, err, shiperr.CodeGitFFMergeDiverged, shiperr.ShipClassTransient, "")
	if out.Head != "" {
		t.Errorf("Head = %q, want none after a failed fast-forward", out.Head)
	}
	if last := f.calls[len(f.calls)-1]; !strings.Contains(last, "merge --ff-only") {
		t.Errorf("last call %q: nothing may run after the failed fast-forward", last)
	}
	if strings.Join(k.events, ",") != "lock "+testPlane+",unlock "+testPlane {
		t.Errorf("lock events %v, want the lock released after the failure", k.events)
	}
}

func TestHubTarget_AFailedBinaryResetWarnsAndTheMergeStillRuns(t *testing.T) {
	f := newFakeGit()
	l, events := newLanding(f)
	f.on("-C "+testPlane+" symbolic-ref -q HEAD", scripted{stdout: "refs/heads/main\n"})
	f.on("-C "+testPlane+" checkout HEAD -- go/evolve", scripted{exit: 1})
	l = l.Targeting(HubTarget{Plane: func(context.Context) (string, error) { return testPlane, nil }, Lock: (&lockLog{}).lock})

	if _, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration()); err != nil {
		t.Fatal(err)
	}

	wantOneEvent(t, *events, CodeBinaryResetFailed, "Landing.Publish", map[string]string{"path": "go/evolve"})
	if last := f.calls[len(f.calls)-1]; !strings.Contains(last, "merge --ff-only") {
		t.Errorf("last call %q, want the merge after the failed reset", last)
	}
}

func TestHubTarget_RefusesAPlaneWhoseHeadIsNotTheBranch(t *testing.T) {
	for name, head := range map[string]string{"another branch": "refs/heads/feature\n", "detached": ""} {
		f := newFakeGit()
		l, _ := newLanding(f)
		f.on("-C "+testPlane+" symbolic-ref -q HEAD", scripted{stdout: head})
		l = l.Targeting(HubTarget{Plane: func(context.Context) (string, error) { return testPlane, nil }, Lock: (&lockLog{}).lock})

		_, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())

		wantShipError(t, err, shiperr.CodeGitDetachedHead, shiperr.ShipClassPrecondition, "")
		for _, call := range f.calls {
			if strings.Contains(call, "merge") || strings.Contains(call, "checkout") {
				t.Errorf("%s: %s ran in a plane that does not hold main", name, call)
			}
		}
	}
}

func TestHubTarget_ARealDetachedHeadExitsOneAndIsTheTypedPrecondition(t *testing.T) {
	f := newFakeGit()
	l, _ := newLanding(f)
	f.on("-C "+testPlane+" symbolic-ref -q HEAD", scripted{exit: 1})
	l = l.Targeting(HubTarget{Plane: func(context.Context) (string, error) { return testPlane, nil }, Lock: (&lockLog{}).lock})

	_, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())

	wantShipError(t, err, shiperr.CodeGitDetachedHead, shiperr.ShipClassPrecondition, "")
}

func TestHubTarget_AHeadReadThatFailsIsATransientGitErrorAndNothingMoves(t *testing.T) {
	for name, scripts := range map[string]scripted{
		"git cannot start":  {err: errors.New("exec failed")},
		"git exits above 1": {exit: 128},
	} {
		f := newFakeGit()
		l, _ := newLanding(f)
		f.on("-C "+testPlane+" symbolic-ref -q HEAD", scripts)
		l = l.Targeting(HubTarget{Plane: func(context.Context) (string, error) { return testPlane, nil }, Lock: (&lockLog{}).lock})

		_, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())

		wantShipError(t, err, shiperr.CodeGitIO, shiperr.ShipClassTransient, "")
		for _, call := range f.calls {
			if strings.Contains(call, "merge") || strings.Contains(call, "checkout") {
				t.Errorf("%s: %s ran after the head read failed", name, call)
			}
		}
	}
}

func TestHubTarget_AFastForwardThatCannotStartNamesTheGitErrorInTheMessage(t *testing.T) {
	f := newFakeGit()
	l := hubLanding(f, &lockLog{}, nil)
	f.on("-C "+testPlane+" merge --ff-only "+testHead, scripted{err: errors.New("exec failed")})

	_, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())

	se := wantShipError(t, err, shiperr.CodeGitFFMergeDiverged, shiperr.ShipClassTransient, "")
	if !strings.Contains(se.Message, "(rc=0): exec failed;") {
		t.Errorf("message %q: want the git error after the rc", se.Message)
	}
}

func TestHubTarget_StopsBeforeAnyGitCallWhenThePlaneOrItsLockFails(t *testing.T) {
	f := newFakeGit()
	l := hubLanding(f, &lockLog{}, errors.New("no plane"))
	_, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())
	wantShipError(t, err, shiperr.CodeGitIO, shiperr.ShipClassPrecondition, "")

	g := newFakeGit()
	l = hubLanding(g, &lockLog{fail: errors.New("busy")}, nil)
	_, err = l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead}, hubIntegration())
	wantShipError(t, err, shiperr.CodeGitIO, shiperr.ShipClassTransient, "")

	if len(f.calls) != 0 || len(g.calls) != 0 {
		t.Errorf("git calls %v %v, want none before the plane and its lock", f.calls, g.calls)
	}
}

func TestHubTarget_ADryRunMovesNothing(t *testing.T) {
	f := newFakeGit()
	k := &lockLog{}
	l := hubLanding(f, k, nil)

	out, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead, DryRun: true}, hubIntegration())

	if err != nil || out.Head != "" || len(f.calls) != 0 || len(k.events) != 0 {
		t.Errorf("out=%+v err=%v calls=%v locks=%v, want nothing at all", out, err, f.calls, k.events)
	}
}

func TestHubTarget_SettleRunsNoGitCommand(t *testing.T) {
	f := newFakeGit()
	l := hubLanding(f, &lockLog{}, nil)
	var logs []string
	in := integration(false)
	in.Log = func(s string) { logs = append(logs, s) }

	l.Settle(context.Background(), in)

	if len(f.calls) != 0 {
		t.Errorf("calls %v, want none: the publish was the fast-forward", f.calls)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "nothing to push") {
		t.Errorf("logs %q, want the one line that says nothing is left to push", logs)
	}
}

func TestRemoteTarget_SettleIsTheFastForwardOfTodayAndPublishIsThePush(t *testing.T) {
	f := newFakeGit()
	l, _ := newLanding(f)
	var logs []string
	in := integration(false)
	in.Log = func(s string) { logs = append(logs, s) }

	l.Settle(context.Background(), in)
	out, err := l.Publish(context.Background(), PushRequest{Branch: testBranch, Commit: testHead, Site: SiteWorktree}, in)

	if err != nil || out.Head != testHead {
		t.Fatalf("Publish = %+v, %v", out, err)
	}
	want := []string{
		"checkout HEAD -- go/evolve [discard]",
		"merge --ff-only " + testHead + " [streams]",
		"push origin " + testHead + ":refs/heads/main [streams]",
	}
	if strings.Join(f.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls\n got %q\nwant %q", f.calls, want)
	}
	if got := logs[len(logs)-1]; got != "[ship] OK: pushed to origin/main" {
		t.Errorf("last log %q, want the push line", got)
	}
}

func TestTargets_NameTheRefThatHoldsMainAndWhetherToCatchUp(t *testing.T) {
	for _, c := range []struct {
		target  Target
		ref     string
		catchUp bool
	}{{RemoteTarget{}, "origin/main", true}, {HubTarget{}, "refs/heads/main", false}} {
		l, _ := newLanding(newFakeGit())
		l = l.Targeting(c.target)
		if l.MainRef("main") != c.ref || l.CatchesUp() != c.catchUp {
			t.Errorf("%T: MainRef=%q CatchesUp=%v, want %q %v", c.target, l.MainRef("main"), l.CatchesUp(), c.ref, c.catchUp)
		}
	}
}

func hubAdmitGit() *fakeGit {
	f := newFakeGit()
	f.on("rev-parse "+testHead+"^{tree}", scripted{stdout: testCommitTree + "\n"})
	f.on("rev-parse refs/heads/main", scripted{stdout: testOriginRef + "\n"})
	f.on("merge-base --is-ancestor "+testHead+" "+testOriginRef, scripted{exit: 1})
	return f
}

func TestHubTarget_AdmitReadsMainWithNoFetchAndResumesAFastForwardableLanding(t *testing.T) {
	f := hubAdmitGit()
	l, _ := newLanding(f)
	l = l.Targeting(HubTarget{})

	v := l.Resume(context.Background(), preparedIntent(), witnessOf(preparedIntent()))

	if v != (Verdict{}) {
		t.Errorf("verdict %+v, want a landing that resumes at its publish", v)
	}
	assertNoRemoteCall(t, f)
}

func TestHubTarget_AdmitSeesALandedCommitAndADivergedMain(t *testing.T) {
	landed := newFakeGit()
	landed.on("rev-parse "+testHead+"^{tree}", scripted{stdout: testCommitTree + "\n"})
	landed.on("rev-parse refs/heads/main", scripted{stdout: testOriginRef + "\n"})
	l, _ := newLanding(landed)
	if v := l.Targeting(HubTarget{}).Admit(context.Background(), preparedIntent()); !v.OnOrigin {
		t.Errorf("verdict %+v, want OnOrigin when main holds the commit", v)
	}

	diverged := hubAdmitGit()
	diverged.on("merge-base --is-ancestor "+testOriginRef+" "+testHead, scripted{exit: 1})
	l, _ = newLanding(diverged)
	v := l.Targeting(HubTarget{}).Admit(context.Background(), preparedIntent())
	if !strings.Contains(v.Declined, "refs/heads/main ("+testOriginRef+") diverged") {
		t.Errorf("verdict %+v, want the divergence of refs/heads/main", v)
	}
	assertNoRemoteCall(t, diverged)
}
