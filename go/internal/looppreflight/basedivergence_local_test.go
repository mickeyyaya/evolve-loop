package looppreflight

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func TestBaseDivergenceProbe_AtLocalComparesWithTheLocalMainAndRunsNoRemoteCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("-C", hub.Plane, "config", "user.name", "t")
	hub.Bare.Git("-C", hub.Plane, "config", "user.email", "t@example.com")
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "--allow-empty", "-m", "main moves on")
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())

	st, err := defaultBaseDivergenceProbe(context.Background(), hub.Unit)

	want := baseState{Branch: "console", Ahead: 0, Behind: 1, Against: "main"}
	if err != nil || st != want {
		t.Fatalf("probe at local = %+v, %v; want %+v", st, err, want)
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("the probe ran remote commands %q", calls)
	}
}

func TestBaseDivergenceProbe_RefusesASourceThatDoesNotResolve(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")

	st, err := defaultBaseDivergenceProbe(context.Background(), hub.Unit)

	if !errors.Is(err, mainsource.ErrMainSourceConflict) || st != (baseState{}) {
		t.Fatalf("probe = %+v, %v; want the conflict error of the resolver", st, err)
	}
}

func TestCheckBaseDivergence_NamesTheMainThatTheProbeComparedWith(t *testing.T) {
	stubProbe(t, func(context.Context, string) (baseState, error) {
		return baseState{Branch: "console", Behind: 2, Against: "main"}, nil
	})

	c := checkBaseDivergence(resolved{projectRoot: "/repo"})

	text := c.Message + c.Detail
	if c.Level != LevelHalt || !strings.Contains(c.Message, "2 commit(s) behind main") || strings.Contains(text, "origin/") {
		t.Fatalf("check = %s %q %q; want a halt that names main and never origin/", c.Level, c.Message, c.Detail)
	}
}
