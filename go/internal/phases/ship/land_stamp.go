package ship

import (
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const codeLandStarted signalcenter.Code = "SHIP_LAND_STARTED"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleShip, codeLandStarted, "the ship started the land step of a landing, after its verify and before the compare of main and the fast-forward; wave latency reads it to split the ship window hold into its ship try and its land step (plan ship-window-verify-outside, slice W0)")
}

func (s *worktreeShip) stampLandStart() {
	shipwindow.MarkLanding(s.ctx)
	s.opts.Signals.Emit(signalcenter.Event{
		Cycle: s.opts.CycleID, RunID: s.opts.RunID, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "land",
		Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityInfo, Code: codeLandStarted,
		Reason: "the land step of the ship started",
	})
}
