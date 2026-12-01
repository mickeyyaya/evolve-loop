package poolrotation_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/poolrotation"
)

func runCapInput() poolrotation.Input {
	return poolrotation.Input{Close: poolrotation.CloseRunCap, Live: 3, Width: 5, Integration: poolrotation.IntegrationEnforce}
}

func TestDecide_ARunCapCloseWithFreeSlotsRotates(t *testing.T) {
	t.Parallel()
	got := poolrotation.Decide(runCapInput())
	want := poolrotation.Decision{Rotate: true, Free: 2, Rule: poolrotation.RuleRunCap}
	if got != want {
		t.Fatalf("Decide = %+v, want %+v", got, want)
	}
}

func TestDecide_OnlyARunCapCloseCanRotate(t *testing.T) {
	t.Parallel()
	for _, c := range []poolrotation.Close{poolrotation.CloseOperatorStop, poolrotation.CloseSystemHalt, poolrotation.CloseDiskFloor, poolrotation.CloseNone} {
		for _, integration := range []string{poolrotation.IntegrationEnforce, "shadow", "none"} {
			for _, first := range []bool{false, true} {
				in := runCapInput()
				in.Close, in.Integration, in.FirstEnforcePool = c, integration, first
				got := poolrotation.Decide(in)
				if got.Rotate || got.Free != 0 || got.Rule != poolrotation.RuleStop {
					t.Errorf("Decide(close %q, integration %q, first %v) = %+v, want a drain with rule stop", c, integration, first, got)
				}
			}
		}
	}
}

func TestCloseOf_FollowsTheOrderOfTheIdleCause(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		state poolrotation.State
		want  poolrotation.Close
	}{
		{"all four flags", poolrotation.State{SystemHalt: true, Held: true, Stopped: true, Capped: true}, poolrotation.CloseSystemHalt},
		{"hold, stop and cap", poolrotation.State{Held: true, Stopped: true, Capped: true}, poolrotation.CloseDiskFloor},
		{"stop and cap", poolrotation.State{Stopped: true, Capped: true}, poolrotation.CloseOperatorStop},
		{"cap only", poolrotation.State{Capped: true}, poolrotation.CloseRunCap},
		{"no flag", poolrotation.State{}, poolrotation.CloseNone},
	}
	for _, c := range cases {
		if got := poolrotation.CloseOf(c.state); got != c.want {
			t.Errorf("%s: CloseOf = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDecide_IntegrationBelowEnforceDrains(t *testing.T) {
	t.Parallel()
	for _, integration := range []string{"shadow", "none", ""} {
		in := runCapInput()
		in.Integration = integration
		got := poolrotation.Decide(in)
		if got.Rotate || got.Free != 0 || got.Rule != poolrotation.RuleIntegrationNotEnforce {
			t.Errorf("Decide(integration %q) = %+v, want a drain with rule integration_not_enforce", integration, got)
		}
	}
}

func TestDecide_TheFirstEnforcePoolDrains(t *testing.T) {
	t.Parallel()
	in := runCapInput()
	in.FirstEnforcePool = true
	got := poolrotation.Decide(in)
	if got.Rotate || got.Free != 0 || got.Rule != poolrotation.RuleFirstEnforcePool {
		t.Fatalf("Decide = %+v, want a drain with rule first_enforce_pool", got)
	}
}

func TestDecide_BothInputsNameTheIntegrationRule(t *testing.T) {
	t.Parallel()
	in := runCapInput()
	in.Integration, in.FirstEnforcePool = "shadow", true
	if got := poolrotation.Decide(in); got.Rule != poolrotation.RuleIntegrationNotEnforce {
		t.Fatalf("Rule = %q, want integration_not_enforce", got.Rule)
	}
}

func TestDecide_FreeIsTheWidthMinusTheLiveSum(t *testing.T) {
	t.Parallel()
	const width = 5
	for live := 0; live <= width; live++ {
		in := runCapInput()
		in.Live, in.Width = live, width
		got := poolrotation.Decide(in)
		if live == width {
			if got.Rotate || got.Free != 0 || got.Rule != poolrotation.RuleNoFreeSlot {
				t.Errorf("live %d: Decide = %+v, want a drain with rule no_free_slot", live, got)
			}
			continue
		}
		if !got.Rotate || got.Free != width-live {
			t.Errorf("live %d: Decide = %+v, want Free %d", live, got, width-live)
		}
	}
}

func TestDecide_FreeNeverExceedsTheWidthAndNeverGoesBelowZero(t *testing.T) {
	t.Parallel()
	in := runCapInput()
	in.Live, in.Width = 7, 5
	if got := poolrotation.Decide(in); got.Free != 0 || got.Rotate || got.Rule != poolrotation.RuleNoFreeSlot {
		t.Errorf("live above width: Decide = %+v, want a drain with Free 0", got)
	}
	in.Live, in.Width = 0, 2
	if got := poolrotation.Decide(in); got.Free != 2 {
		t.Errorf("width 2: Free = %d, want 2, the width and not the fleet target", got.Free)
	}
}

func TestDecide_StopComesBeforeNoFreeSlot(t *testing.T) {
	t.Parallel()
	in := runCapInput()
	in.Close, in.Live = poolrotation.CloseOperatorStop, 5
	if got := poolrotation.Decide(in); got.Rule != poolrotation.RuleStop {
		t.Fatalf("Rule = %q, want stop", got.Rule)
	}
}

func TestDecide_NoFreeSlotComesBeforeTheIntegrationRules(t *testing.T) {
	t.Parallel()
	in := runCapInput()
	in.Live, in.Integration, in.FirstEnforcePool = 5, "shadow", true
	if got := poolrotation.Decide(in); got.Rule != poolrotation.RuleNoFreeSlot {
		t.Fatalf("Rule = %q, want no_free_slot", got.Rule)
	}
}
