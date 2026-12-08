package deliverable

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasespec"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestNewReviewerWithCatalog_ReportsAnUnregisteredPhaseOnceAtRegistration(t *testing.T) {
	cat, problems := phasespec.Catalog{}.Merge([]phasespec.PhaseSpec{{Name: "no-contract-phase", Kind: "command"}})
	if len(problems) > 0 {
		t.Fatalf("catalog merge: %v", problems)
	}
	center := signalcenter.New()
	var reports []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) {
		if e.Phase == "no-contract-phase" {
			reports = append(reports, e)
		}
	})
	NewReviewerWithCatalog(config.StageOff, cat, WithSignals(center))
	if len(reports) != 1 {
		t.Fatalf("want exactly one registration report, got %d: %+v", len(reports), reports)
	}
	if reports[0].Kind != signalcenter.KindConfigWarning || reports[0].Severity != signalcenter.SeverityWarn {
		t.Fatalf("an unregistered phase is a config warning, never a pass: %+v", reports[0])
	}
}
