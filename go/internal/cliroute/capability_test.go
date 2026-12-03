package cliroute_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/profiles"
)

func lacksCapabilities(lacking map[string][]string) func(driver, capability string) bool {
	return func(driver, capability string) bool {
		for _, c := range lacking[driver] {
			if c == capability {
				return true
			}
		}
		return false
	}
}

func capabilityRouter(t *testing.T, pol policy.Policy, prof profiles.Profile, lacks func(string, string) bool) *cliroute.Router {
	t.Helper()
	table, findings := cliroute.Compile(pol, nil, cliroute.SingleProfile{Agent: prof.Name, Profile: &prof}, override(prof.Name, llmroute.AgentOverride{}))
	if errs := errorFindings(findings); len(errs) > 0 {
		t.Fatalf("Compile reported errors: %+v", errs)
	}
	return mustRouter(t, table, cliroute.Host{LookPath: everyBinary(), Lacks: lacks})
}

func needsRequest() cliroute.Request {
	return cliroute.Request{Agent: "builder", Phase: "build", DefaultModel: "balanced"}
}

func needing(prof profiles.Profile, needs ...string) profiles.Profile {
	prof.Needs = needs
	return prof
}

func policies() map[string]policy.Policy {
	multi := policy.CLIRouting{CLIs: []string{"claude", "agy", "ollama"}, AfterChain: "stop"}
	return map[string]policy.Policy{"legacy": {}, "declared": routingPolicy(multi)}
}

func TestResolve_ASeatThatNeedsEditKeepsOnlyTheDriversThatHaveIt(t *testing.T) {
	t.Parallel()
	lacks := lacksCapabilities(map[string][]string{"ollama-tmux": {"edit"}, "agy-tmux": {"shell"}})
	cases := []struct {
		name  string
		prof  profiles.Profile
		needs []string
		want  []string
		note  string
	}{
		{"kept: every driver has it", builderProfile("claude-tmux", "agy-tmux"), []string{"edit"}, []string{"claude-tmux", "agy-tmux"}, ""},
		{"dropped: one driver lacks it", builderProfile("ollama-tmux", "claude-tmux"), []string{"edit"}, []string{"claude-tmux"}, "[ollama-tmux] dropped: no capability edit"},
		{"dropped: the second need drops another", builderProfile("claude-tmux", "agy-tmux", "ollama-tmux"), []string{"edit", "shell"}, []string{"claude-tmux"}, "[agy-tmux] dropped: no capability shell"},
		{"kept: no needs", builderProfile("ollama-tmux", "claude-tmux"), nil, []string{"ollama-tmux", "claude-tmux"}, ""},
	}
	for name, pol := range policies() {
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				d := mustResolve(t, capabilityRouter(t, pol, needing(tc.prof, tc.needs...), lacks), needsRequest())
				if !reflect.DeepEqual(d.Plan.Candidates, tc.want) {
					t.Fatalf("chain = %v, want %v (trace %v)", d.Plan.Candidates, tc.want, d.Trace)
				}
				if tc.note != "" && !strings.Contains(strings.Join(d.Trace, "\n"), tc.note) {
					t.Fatalf("trace = %v, want the note %q", d.Trace, tc.note)
				}
				if tc.note == "" && strings.Contains(strings.Join(d.Trace, "\n"), "no capability") {
					t.Fatalf("trace = %v, want no capability note", d.Trace)
				}
			})
		}
	}
}

func TestResolve_ASeatThatNeedsEditIsRefusedWhenNoDriverOfTheChainHasIt(t *testing.T) {
	t.Parallel()
	lacks := lacksCapabilities(map[string][]string{"ollama-tmux": {"edit"}, "agy-tmux": {"shell"}})
	cases := []struct {
		name    string
		prof    profiles.Profile
		needs   []string
		want    string
		dropped []string
	}{
		{"one need", builderProfile("ollama-tmux"), []string{"edit"}, "edit", []string{"ollama-tmux"}},
		{"the second need empties the chain", builderProfile("agy-tmux", "ollama-tmux"), []string{"edit", "shell"}, "shell", []string{"agy-tmux"}},
	}
	for name, pol := range policies() {
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := capabilityRouter(t, pol, needing(tc.prof, tc.needs...), lacks).Resolve(needsRequest())

				var capErr *cliroute.CapabilityError
				if !errors.Is(err, cliroute.ErrRefused) || !errors.As(err, &capErr) {
					t.Fatalf("err = %v, want a refused route carrying a CapabilityError", err)
				}
				if capErr.Capability != tc.want || !reflect.DeepEqual(capErr.Dropped, tc.dropped) {
					t.Fatalf("CapabilityError = %+v, want %s and %v", capErr, tc.want, tc.dropped)
				}
				wantRule := mustResolve(t, capabilityRouter(t, pol, tc.prof, lacks), needsRequest()).Rule
				if capErr.Rule == "" || capErr.Rule != wantRule {
					t.Fatalf("CapabilityError rule = %q, want %q", capErr.Rule, wantRule)
				}
			})
		}
	}
}

func TestResolve_AHostThatJudgesNoCapabilityLeavesTheChainWholeAndSaysSo(t *testing.T) {
	t.Parallel()
	for name, pol := range policies() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := mustResolve(t, capabilityRouter(t, pol, needing(builderProfile("ollama-tmux", "claude-tmux"), "edit"), nil), needsRequest())
			if !reflect.DeepEqual(d.Plan.Candidates, []string{"ollama-tmux", "claude-tmux"}) {
				t.Fatalf("chain = %v, want the whole chain", d.Plan.Candidates)
			}
			if !strings.Contains(strings.Join(d.Trace, "\n"), "does not judge capabilities") {
				t.Fatalf("trace = %v, want the unjudged note", d.Trace)
			}
		})
	}
}

func TestCapabilityError_NamesTheRuleTheCapabilityAndEveryDroppedCLI(t *testing.T) {
	t.Parallel()
	err := &cliroute.CapabilityError{Rule: "agents:builder", Capability: "edit", Dropped: []string{"ollama-tmux", "ollama"}}

	got := err.Error()
	for _, part := range []string{"agents:builder", "edit", "ollama-tmux", "ollama]"} {
		if !strings.Contains(got, part) {
			t.Fatalf("Error() = %q, want it to mention %q", got, part)
		}
	}
}
