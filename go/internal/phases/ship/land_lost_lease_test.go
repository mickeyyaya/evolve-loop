package ship

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestShipWindowLost_TheSignalCarriesTheStepOfTheHolder(t *testing.T) {
	t.Parallel()
	for _, step := range []string{shipwindow.StepHold, shipwindow.StepLand} {
		center := signalcenter.New()
		opts := &Options{CycleID: 7, RunID: "run-7", Signals: center}

		opts.shipWindowOptions(&RunResult{}).OnLost(&shipwindow.LostError{Reason: "the hold passed the hard cap", Step: step})

		var got []signalcenter.Event
		for _, e := range center.Recent() {
			if e.Code == CodeShipWindowLeaseBroken {
				got = append(got, e)
			}
		}
		if len(got) != 1 || got[0].Fields["step"] != step || got[0].Fields["role"] != "holder" {
			t.Errorf("step %q: lease-broken events = %+v, want one holder event with fields.step=%s", step, got, step)
		}
	}
}
