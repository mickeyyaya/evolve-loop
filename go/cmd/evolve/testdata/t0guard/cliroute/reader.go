package cliroute

import "github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"

func windowGranted(e signalcenter.Event) bool {
	return e.Code == signalcenter.CodeShipWindowAcquired
}
