package treeidentity_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

func TestDecide_OnlyAGreenGuardVerdictSkips(t *testing.T) {
	t.Parallel()
	proof := treeidentity.Proof{Result: treeidentity.ProofIdentical, ChangePaths: []string{"go/internal/a/a.go"}}
	var zero treeidentity.GuardVerdict
	cases := []struct {
		name   string
		guards treeidentity.GuardVerdict
		want   bool
	}{
		{"the zero value", zero, false},
		{"unjudged", treeidentity.GuardUnjudged, false},
		{"red", treeidentity.GuardRed, false},
		{"green", treeidentity.GuardGreen, true},
	}
	for _, tc := range cases {
		got := treeidentity.Decide(proof, true, tc.guards)
		if got.WouldSkip != tc.want {
			t.Errorf("%s: WouldSkip = %v, want %v", tc.name, got.WouldSkip, tc.want)
		}
		if got.Guards != tc.guards {
			t.Errorf("%s: Guards = %v, want it kept in the record", tc.name, got.Guards)
		}
	}
}

func TestGuardVerdict_TheZeroValueIsUnjudged(t *testing.T) {
	t.Parallel()
	var zero treeidentity.GuardVerdict
	if zero != treeidentity.GuardUnjudged {
		t.Fatalf("zero value = %v, want GuardUnjudged", zero)
	}
	want := map[treeidentity.GuardVerdict]string{
		treeidentity.GuardUnjudged: "unjudged",
		treeidentity.GuardGreen:    "green",
		treeidentity.GuardRed:      "red",
	}
	for v, s := range want {
		if v.String() != s {
			t.Errorf("String(%d) = %q, want %q", v, v.String(), s)
		}
	}
}
