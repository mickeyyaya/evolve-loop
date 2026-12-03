//go:build integration

package ship

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/shiptest"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestDeliver_TheRecordNamesTheCycleBranchThatShipMoves(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{policy.FleetIntegrationShadow, policy.FleetIntegrationEnforce} {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()
			l, _, res, err, _ := shipLane(t, fleetIntegration(stage), nil)
			if err != nil || res.ExitCode != ExitOK {
				t.Fatalf("ship: exit=%v err=%v logs=%v", res.ExitCode, err, res.Logs)
			}

			rec := recordOf(t, l)

			if rec.LaneRef != shiptest.LandingBranch {
				t.Fatalf("lane_ref = %q, want the cycle branch %q", rec.LaneRef, shiptest.LandingBranch)
			}
			if stage == policy.FleetIntegrationEnforce && l.Tip(t) != rec.Commits[len(rec.Commits)-1].SHA {
				t.Fatalf("the branch %q is at %s, want the last commit of the record %s", rec.LaneRef, l.Tip(t), rec.Commits[len(rec.Commits)-1].SHA)
			}
		})
	}
}
