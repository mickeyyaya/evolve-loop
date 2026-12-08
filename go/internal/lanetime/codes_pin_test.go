package lanetime_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

func TestParkCodes_MatchTheRegisteredCodes(t *testing.T) {
	t.Parallel()
	if lanetime.CodeQuotaPaused != string(core.CodeQuotaPaused) || lanetime.CodeMainRedParked != string(core.CodeMainRedParked) {
		t.Errorf("lanetime codes %q, %q; want the registered %q, %q", lanetime.CodeQuotaPaused, lanetime.CodeMainRedParked, core.CodeQuotaPaused, core.CodeMainRedParked)
	}
}
