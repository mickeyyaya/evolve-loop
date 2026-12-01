package policy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestCoverChangedConfig_EnforcesUntilThePolicySaysOtherwise(t *testing.T) {
	for name, tc := range map[string]struct {
		p    policy.Policy
		want string
	}{
		"an absent block enforces": {policy.Policy{}, "enforce"},
		"an empty block enforces":  {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{}}, "enforce"},
		"an explicit shadow wins":  {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{Stage: "shadow"}}, "shadow"},
		"an explicit off wins":     {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{Stage: "off"}}, "off"},
	} {
		if got := tc.p.CoverChangedConfig().Stage; got != tc.want {
			t.Errorf("%s: stage = %q, want %q", name, got, tc.want)
		}
	}
}

func TestCoverChangedConfig_TheSingleRunCutShadowsUntilThePolicySaysOtherwise(t *testing.T) {
	for name, tc := range map[string]struct {
		p    policy.Policy
		want string
	}{
		"an absent block shadows":  {policy.Policy{}, "shadow"},
		"an empty block shadows":   {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{}}, "shadow"},
		"a stage alone leaves it":  {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{Stage: "enforce"}}, "shadow"},
		"an explicit enforce wins": {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{SingleRun: "enforce"}}, "enforce"},
		"an explicit off wins":     {policy.Policy{CoverChanged: &policy.CoverChangedPolicy{SingleRun: "off"}}, "off"},
	} {
		if got := string(tc.p.CoverChangedConfig().SingleRun); got != tc.want {
			t.Errorf("%s: single_run = %q, want %q", name, got, tc.want)
		}
	}
}

func TestCoverChangedConfig_TheSingleRunCutReachesTheFloorFromPolicyJSONAndRefusesAWrongWord(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.json"), filepath.Join(dir, "bad.json")
	if err := os.WriteFile(good, []byte(`{"cover_changed":{"single_run":"enforce"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(`{"cover_changed":{"single_run":"maybe"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := policy.Load(good)
	if err != nil || p.CoverChangedConfig().SingleRun != "enforce" {
		t.Fatalf("Load(good) = %v, %v; want single_run enforce", p.CoverChangedConfig().SingleRun, err)
	}
	if _, err := policy.Load(bad); err == nil {
		t.Error("a single_run word outside off, shadow and enforce must be refused")
	}
}

func TestCoverChangedConfig_TheStageReachesTheFloorFromPolicyJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"cover_changed":{"stage":"shadow"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := policy.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.CoverChangedConfig().Stage; got != "shadow" {
		t.Errorf("stage = %q, want shadow", got)
	}
}
