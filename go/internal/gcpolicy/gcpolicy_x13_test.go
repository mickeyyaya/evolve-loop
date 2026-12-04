package gcpolicy_test

import (
	"encoding/json"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
)

func TestX13_ReviewPolicyDefaultsAndOverrides(t *testing.T) {
	var def gcpolicy.ReviewPolicy
	if got := def.CounterTolerancePct(); got != 10 {
		t.Errorf("default CounterTolerancePct = %v, want 10", got)
	}
	var chk gcpolicy.ReviewCheckPolicy
	if !chk.RetryAllowed(true) || chk.RetryAllowed(false) {
		t.Errorf("RetryAllowed without override did not return default")
	}

	raw := `{"review":{"cache_counter_tolerance_pct":15,"checks":{"gocache":{"action":"file-item","retry":false,"tolerance_pct":5}}}}`
	var p gcpolicy.Policy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := p.Review.CounterTolerancePct(); got != 15 {
		t.Errorf("CounterTolerancePct = %v, want 15", got)
	}
	gcCfg := p.Review.Checks["gocache"]
	if gcCfg.Action != "file-item" || gcCfg.RetryAllowed(true) {
		t.Errorf("gocache check config = %+v, want file-item and retry false", gcCfg)
	}

	byCheck := gcpolicy.ReviewPolicy{Checks: map[string]gcpolicy.ReviewCheckPolicy{"gocache": {TolerancePct: 7}}}
	if got := byCheck.CounterTolerancePct(); got != 7 {
		t.Errorf("gocache TolerancePct = %v, want 7", got)
	}
	byAlias := gcpolicy.ReviewPolicy{Checks: map[string]gcpolicy.ReviewCheckPolicy{"cache": {TolerancePct: 3}}}
	if got := byAlias.CounterTolerancePct(); got != 3 {
		t.Errorf("cache TolerancePct = %v, want 3", got)
	}
}
