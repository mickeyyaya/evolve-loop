package inboxmover

import (
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func TestOriginMainHead_AtLocalReadsTheLocalMainWithNoRemoteCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())

	head, err := originMainHead(hub.Plane)

	if want := hub.Bare.Git("rev-parse", "refs/heads/main"); err != nil || head != want {
		t.Fatalf("originMainHead = %q, %v; want the commit of refs/heads/main %q", head, err, want)
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("originMainHead ran remote commands %q", calls)
	}
}

func TestOriginMainHead_RefusesASourceThatDoesNotResolve(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")

	head, err := originMainHead(hub.Plane)

	if !errors.Is(err, mainsource.ErrMainSourceConflict) || head != "" {
		t.Fatalf("originMainHead = %q, %v; want the error of the resolver and no head", head, err)
	}
}
