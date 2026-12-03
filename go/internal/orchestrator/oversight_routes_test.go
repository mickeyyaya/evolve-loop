package orchestrator

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestOversightRoutes_FollowThePolicyChannelTable(t *testing.T) {
	t.Parallel()
	routes := oversightRoutes()
	want := map[string]string{}
	for _, c := range policy.EventsDefaults().Channels {
		want[c.Name] = c.Route
	}

	for _, name := range []string{"loop", "errors", "ship"} {
		if routes[name] != want[name] {
			t.Errorf("oversight route of %s = %q, want the policy route %q", name, routes[name], want[name])
		}
	}
	if routes["cycle"] == "" {
		t.Errorf("the cycle route must stay set: %+v", routes)
	}
}
