package mainsync_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsync"
)

func TestRun_AtLocalIsCurrentAndRunsNoRemoteCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())
	gated := false

	res := mainsync.Run(context.Background(), gitexec.Default(hub.Plane), mainsync.Policy{
		Gate: func(context.Context, gitexec.MainRelation) error { gated = true; return nil },
	})

	if res.Outcome != mainsync.OutcomeCurrent || res.Err != nil {
		t.Fatalf("Run at local = %+v; want the outcome current", res)
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("Run at local ran remote commands %q; want none", calls)
	}
	if gated {
		t.Fatal("the gate ran at local; it reads GitHub CI of origin/main")
	}
}

func TestRun_ASourceThatDoesNotResolveIsReportedAndNothingIsFetched(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())

	res := mainsync.Run(context.Background(), gitexec.Default(hub.Plane), mainsync.Policy{})

	if res.Outcome != mainsync.OutcomeSourceFailed || !errors.Is(res.Err, mainsource.ErrMainSourceConflict) {
		t.Fatalf("Run = %+v; want the outcome source-failed with the conflict of the resolver", res)
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("Run fetched after a source that does not resolve: %q", calls)
	}
}
