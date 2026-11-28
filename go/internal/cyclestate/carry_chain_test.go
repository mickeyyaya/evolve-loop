package cyclestate

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCycleState_CarryChainRoundTripsAndIsOmittedWhenAbsent(t *testing.T) {
	t.Parallel()

	empty, err := json.Marshal(CycleState{CycleID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(empty), "carry_chain") {
		t.Fatalf("a cycle with no carry wrote %s, want no carry_chain key", empty)
	}

	in := CycleState{CycleID: 7, Carry: &CarryChain{Hops: 2, AuditedBase: "base", Tree: "tree"}}
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out CycleState
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Carry == nil || *out.Carry != *in.Carry {
		t.Fatalf("carry chain = %+v, want %+v", out.Carry, in.Carry)
	}
}
