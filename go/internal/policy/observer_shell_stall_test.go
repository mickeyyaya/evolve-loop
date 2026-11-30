package policy

import "testing"

func TestObserverConfig_BackgroundStallSOverrideWinsOverTheDefault(t *testing.T) {
	s := 90
	got := Policy{Observer: &ObserverPolicy{BackgroundStallS: &s}}.ObserverConfig()
	if got.BackgroundStallS == nil || *got.BackgroundStallS != 90 {
		t.Fatalf("BackgroundStallS = %v, want 90", got.BackgroundStallS)
	}
}
