package landing

import (
	"context"
	"testing"
)

func TestPush_TheCredentialProbeRunsOnceBeforeARealPushAndNeverChangesIt(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		req       PushRequest
		wantProbe int
		wantCalls int
		wantErr   bool
	}{
		{"direct push", pushReq(SiteDirect), 1, 2, false},
		{"dry run", PushRequest{Branch: testBranch, Site: SiteDirect, DryRun: true}, 0, 0, false},
		{"worktree push without a commit", PushRequest{Branch: testBranch, Site: SiteWorktree}, 0, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeGit()
			probes := 0
			l := New(f.git, f.streams, WithCredentialProbe(func(context.Context) { probes++ }))
			_, err := l.Push(context.Background(), c.req)
			if (err != nil) != c.wantErr || probes != c.wantProbe || len(f.calls) != c.wantCalls {
				t.Fatalf("err=%v probes=%d calls=%v; want err=%v probes=%d calls=%d", err, probes, f.calls, c.wantErr, c.wantProbe, c.wantCalls)
			}
		})
	}
}

func TestPush_TheCredentialProbeRunsBeforeAnyGitCall(t *testing.T) {
	t.Parallel()
	f := newFakeGit()
	callsAtProbe := -1
	l := New(f.git, f.streams, WithCredentialProbe(func(context.Context) { callsAtProbe = len(f.calls) }))
	if _, err := l.Push(context.Background(), pushReq(SiteDirect)); err != nil {
		t.Fatal(err)
	}
	if callsAtProbe != 0 {
		t.Fatalf("the probe ran after %d git calls, want 0", callsAtProbe)
	}
}

func TestPush_WithoutAProbeThePushStillRuns(t *testing.T) {
	t.Parallel()
	f := newFakeGit()
	if _, err := New(f.git, f.streams).Push(context.Background(), pushReq(SiteDirect)); err != nil || len(f.calls) != 2 {
		t.Fatalf("err=%v calls=%v", err, f.calls)
	}
}
