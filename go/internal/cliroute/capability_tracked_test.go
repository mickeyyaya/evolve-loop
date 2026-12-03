package cliroute_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute/cliroutetest"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/profiles"
)

type routed struct {
	Decision cliroute.Decision
	Err      string
}

func routeTracked(t *testing.T, router *cliroute.Router, name string) routed {
	t.Helper()
	d, err := router.Resolve(cliroute.Request{Agent: name, DefaultModel: "balanced"})
	if err != nil {
		return routed{Err: err.Error()}
	}
	return routed{Decision: d}
}

func trackedPolicies(t *testing.T) map[string]policy.Policy {
	t.Helper()
	tracked, err := policy.Load(filepath.Join(cliroutetest.RepoRoot(t), ".evolve", "policy.json"))
	if err != nil {
		t.Fatalf("load the tracked policy: %v", err)
	}
	return map[string]policy.Policy{
		"tracked":  tracked,
		"declared": trackedPolicyWithRouting(t, []string{"agy", "claude"}, policy.DefaultFloors()),
	}
}

func TestResolve_ACapabilityCheckChangesNothingForAnyTrackedProfile(t *testing.T) {
	t.Parallel()
	loader := profiles.NewFromDir(filepath.Join(cliroutetest.RepoRoot(t), ".evolve", "profiles"))
	names, err := loader.List()
	if err != nil || len(names) == 0 {
		t.Fatalf("List = %v, %v; want the tracked profiles", names, err)
	}
	hosts := map[string]func(string, string) bool{
		"judges nothing":   nil,
		"lacks nothing":    func(string, string) bool { return false },
		"lacks everything": func(string, string) bool { return true },
	}
	for polName, pol := range trackedPolicies(t) {
		table, findings := cliroute.Compile(pol, realCatalog(t), loader)
		if errs := errorFindings(findings); len(errs) > 0 {
			t.Fatalf("%s: Compile reported errors: %+v", polName, errs)
		}
		baseline := mustRouter(t, table, cliroute.Host{LookPath: everyBinary()})
		for hostName, lacks := range hosts {
			checked := mustRouter(t, table, cliroute.Host{LookPath: everyBinary(), Lacks: lacks})
			for _, name := range names {
				want := routeTracked(t, baseline, name)
				got := routeTracked(t, checked, name)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s/%s/%s: routed %+v, want the unchecked result %+v", polName, hostName, name, got, want)
				}
			}
		}
	}
}
