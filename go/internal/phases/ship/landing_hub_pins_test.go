package ship

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestRepairResumeUnpushedAtLocalRunsNoRemoteCommand(t *testing.T) {
	t.Parallel()
	opts, r, _, res := scriptedHubLanding(t, "")
	r.on("symbolic-ref --short HEAD", scriptedCall{stdout: "main\n"})
	r.on("rev-parse refs/heads/main", scriptedCall{stdout: pinOriginRef + "\n"})
	r.on("merge-base --is-ancestor "+pinHead+" "+pinOriginRef, scriptedCall{exit: 1})
	r.on("merge-base --is-ancestor "+pinOriginRef+" "+pinHead, scriptedCall{exit: 0})
	r.on("merge-base --is-ancestor main "+pinHead, scriptedCall{exit: 0})

	repairResumeUnpushed(context.Background(), opts, res, &core.ShipError{Debug: map[string]string{"audited": pinOriginRef}})

	assertNoRemoteCommand(t, r)
	if !containsRun(r.argvs(), "merge --ff-only "+pinHead) {
		t.Errorf("argv %q: the repair never reached the publish of the plane", r.argvs())
	}
}

func TestReleaseClassAtLocalStillPushes(t *testing.T) {
	t.Parallel()
	opts, r, _, res := scriptedHubLanding(t, "")
	opts.Class = ClassRelease
	opts.source = policy.MainSourceLocal

	if err := pushWithRepair(context.Background(), opts, res, landing.PushRequest{Branch: pinBranch, Site: landing.SiteDirect}); err != nil {
		t.Fatalf("pushWithRepair: %v", err)
	}

	if !containsRun(r.argvs(), "push origin") {
		t.Errorf("argv %q: a release at local keeps the remote push", r.argvs())
	}
}

func TestHubLandingRefusesAMainThatIsNoLongerLocal(t *testing.T) {
	t.Parallel()
	opts, r, s, _ := scriptedHubLanding(t, "")
	opts.ResolveMain = func(context.Context, string) (mainsource.Main, error) {
		return mainsource.Main{Source: policy.MainSourceGitHub, Plane: opts.ProjectRoot}, nil
	}

	err := s.land("")

	mustShipErr(t, err)
	for _, a := range r.argvs() {
		if strings.Contains(a, "merge --ff-only") {
			t.Errorf("%s ran although the live resolve says main is not local", a)
		}
	}
}

type repairedTarget struct{ landing.RemoteTarget }

func (repairedTarget) Publish(context.Context, *landing.Landing, landing.PushRequest, landing.Integration) (landing.PushResult, error) {
	return landing.PushResult{Head: pinHead, RepairAttempted: true, RepairOutcome: landing.RepairDeclined}, nil
}

func TestPublishLandingRecordsTheRepairOutcomeOfThePublish(t *testing.T) {
	t.Parallel()
	opts, _, _, res := scriptedHubLanding(t, "")
	opts.land = landing.New(nil, nil).Targeting(repairedTarget{})

	err := publishLanding(context.Background(), opts, res, landing.PushRequest{Branch: pinBranch}, landing.Integration{})

	if err != nil {
		t.Fatalf("publishLanding: %v", err)
	}
	if !opts.repairAttempted[core.CodeGitPushRejected] || res.RepairAttempted != string(core.CodeGitPushRejected) {
		t.Errorf("repairAttempted=%v result=%q, want the attempt recorded", opts.repairAttempted, res.RepairAttempted)
	}
	if res.RepairOutcome != string(landing.RepairDeclined) || res.CommitSHA != pinHead {
		t.Errorf("outcome=%q commit=%q, want declined and the published head", res.RepairOutcome, res.CommitSHA)
	}
}

func TestLocalSourceLandedByIdentityComparesWithRefsHeadsMain(t *testing.T) {
	t.Parallel()
	opts, r, _, _ := scriptedHubLanding(t, "")
	opts.Integration = &Integration{}
	rec := integration.DeliverableRecord{
		Wave: "wave-1", Cycle: 7, Trailer: "t",
		Commits: []integration.CommitIdentity{{SHA: pinHead, BaseSHA: pinOriginRef, PatchID: "pid"}},
	}
	if _, err := integration.WriteRecord(integration.WaveDir(opts.ProjectRoot, "wave-1"), rec); err != nil {
		t.Fatal(err)
	}
	r.on("symbolic-ref --short HEAD", scriptedCall{stdout: "main\n"})
	r.on("merge-base --is-ancestor "+pinHead+" HEAD", scriptedCall{exit: 1})
	r.on("merge-base --is-ancestor "+pinHead+" refs/heads/main", scriptedCall{exit: 1})
	r.on("-C "+opts.ProjectRoot+" diff-tree -p -U1 --root --end-of-options "+pinHead, scriptedCall{stdout: "diff\n"})
	r.on("patch-id --verbatim", scriptedCall{stdout: "pid 0\n"})

	isLanded(context.Background(), opts, pinHead)

	assertNoRemoteCommand(t, r)
	if !containsRun(r.argvs(), pinOriginRef+"..refs/heads/main") {
		t.Errorf("argv %q: the identity probe never read refs/heads/main", r.argvs())
	}
}
