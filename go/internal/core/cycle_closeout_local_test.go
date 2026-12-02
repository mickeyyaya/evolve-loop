package core

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestDossierDestinationAtLocalIsPendingForEachCycle(t *testing.T) {
	t.Parallel()
	local := mainsource.Main{Source: policy.MainSourceLocal}
	github := mainsource.Main{Source: policy.MainSourceGitHub}
	for name, tc := range map[string]struct {
		main       *mainsource.Main
		configured DossierDestination
		env        map[string]string
		want       DossierDestination
	}{
		"local, a cycle outside the fleet":    {&local, DossierCommitted, nil, DossierPending},
		"local, a fleet lane":                 {&local, DossierCommitted, map[string]string{"EVOLVE_FLEET": "1"}, DossierPending},
		"local, files only stays files only":  {&local, DossierFilesOnly, nil, DossierFilesOnly},
		"github, a cycle outside the fleet":   {&github, DossierCommitted, nil, DossierCommitted},
		"no resolved source keeps committing": {nil, DossierCommitted, nil, DossierCommitted},
	} {
		o := &Orchestrator{dossierDestination: tc.configured, worktree: gitWorktree{main: tc.main}}
		cr := &cycleRun{o: o, req: CycleRequest{Env: tc.env}}

		if got := cr.dossierDestination(); got != tc.want {
			t.Errorf("%s: destination = %d, want %d", name, got, tc.want)
		}
	}
}
