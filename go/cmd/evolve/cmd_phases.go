package main

import "github.com/mickeyyaya/evolve-loop/go/internal/cli/phasecmd"

func init() {
	registerVerb(subcommand{Name: "phases", Summary: "List/validate/scaffold phase definitions (the phase catalog)", Group: "run", Run: phasecmd.RunPhases})
	registerVerb(subcommand{Name: "serve-phase", Summary: "Envelope-framed phase subprocess", Group: "run", Run: phasecmd.NewRunServePhase(rootRouterInstaller)})
	registerVerb(subcommand{Name: "phase-watchdog", Summary: "Activity-based stall watchdog", Group: "run", Run: phasecmd.RunPhaseWatchdog})
	registerVerb(subcommand{Name: "phase-observer", Summary: "Stream-json tail + stall detect", Group: "run", Run: phasecmd.RunPhaseObserver})
	registerVerb(subcommand{Name: "phase-inventory", Summary: "Build phase inventory cache (the advisor's phase index)", Group: "run", Run: phasecmd.RunPhaseInventory})
}
