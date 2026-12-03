package runner

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/promptboundary"
)

func TestStaticPrefix_RoundTripsBaseCycleContext(t *testing.T) {
	body := "PERSONA\n\nrules body"
	req := core.PhaseRequest{Cycle: 42, GoalHash: "abc123", ProjectRoot: "/proj", Workspace: "/ws"}

	got := promptboundary.StaticPrefix(BaseCycleContext(body, req))
	if got != body {
		t.Errorf("promptboundary.StaticPrefix(BaseCycleContext(...)) = %q, want the untouched body %q", got, body)
	}
	for _, dyn := range []string{"42", "abc123", "/proj", "/ws"} {
		if strings.Contains(got, dyn) {
			t.Errorf("per-cycle dynamic value %q leaked into the cache-stable prefix", dyn)
		}
	}
}

func TestStaticPrefix_DetectsDynamicByteAboveBoundary(t *testing.T) {
	t.Parallel()
	req := core.PhaseRequest{Cycle: 42, GoalHash: "cafe", ProjectRoot: "/proj", Workspace: "/ws/42"}
	clean := BaseCycleContext("BODY", req)
	mutated := "- cycle: 200\n" + clean

	cleanPrefix := promptboundary.StaticPrefix(clean)
	mutatedPrefix := promptboundary.StaticPrefix(mutated)
	if mutatedPrefix == cleanPrefix {
		t.Fatalf("StaticPrefix ignored a dynamic line injected above the boundary: %q", mutatedPrefix)
	}
	if !strings.Contains(mutatedPrefix, "- cycle: 200") {
		t.Errorf("mutated prefix must keep the injected line, got %q", mutatedPrefix)
	}
}

func TestStaticPrefix_EmptyBodyIsStableEmptyAcrossCycles(t *testing.T) {
	t.Parallel()
	reqA := core.PhaseRequest{Cycle: 1, GoalHash: "g1", ProjectRoot: "/p", Workspace: "/w1"}
	reqB := core.PhaseRequest{Cycle: 2, GoalHash: "g2", ProjectRoot: "/p", Workspace: "/w2"}

	prefixA := promptboundary.StaticPrefix(BaseCycleContext("", reqA))
	prefixB := promptboundary.StaticPrefix(BaseCycleContext("", reqB))
	if prefixA != "" || prefixB != "" {
		t.Errorf("empty body must give an empty prefix, got %q and %q", prefixA, prefixB)
	}
}

func TestStaticPrefix_NoBoundaryIsWholePrompt(t *testing.T) {
	prompt := "free-form prompt with no cycle context block"
	if got := promptboundary.StaticPrefix(prompt); got != prompt {
		t.Errorf("promptboundary.StaticPrefix(%q) = %q, want the whole prompt back", prompt, got)
	}
}

func TestBaseRunner_ComposePrompt_DelegatesToHooks(t *testing.T) {
	hooks := &fakeHooks{phase: "scout", agent: "evolve-scout", model: "auto",
		prompt: "hook-composed prompt"}
	br := New(Options{Hooks: hooks, Bridge: &fakeBridge{}, Prompts: fakePromptsFS("evolve-scout", "agent body")})

	req := core.PhaseRequest{Cycle: 9, GoalHash: "gh9"}
	if got := br.ComposePrompt("inline body", req); got != "hook-composed prompt" {
		t.Errorf("ComposePrompt = %q, want the hooks' composition verbatim", got)
	}
	if hooks.gotComposeBody != "inline body" {
		t.Errorf("hooks received body %q, want the inline body passed through", hooks.gotComposeBody)
	}
	if hooks.gotComposeReq.Cycle != 9 || hooks.gotComposeReq.GoalHash != "gh9" {
		t.Errorf("hooks received req %+v, want the caller's request passed through", hooks.gotComposeReq)
	}
}
