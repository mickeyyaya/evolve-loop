package ship

import "github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"

const codeShipWindowAcquired = "SHIP_WINDOW_ACQUIRED"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleShip, signalcenter.CodeShipWindowAcquired, "doc")
}

func emit(c *signalcenter.Center) {
	c.Emit(signalcenter.Event{Code: signalcenter.CodeShipWindowAcquired})
}
