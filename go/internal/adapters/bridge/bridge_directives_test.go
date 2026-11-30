package bridge

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/promptboundary"
)

func TestInjectOperatorDirectives(t *testing.T) {
	t.Parallel()
	if got := injectOperatorDirectives("BODY", ""); got != "BODY" {
		t.Errorf("empty directives must pass through, got %q", got)
	}
	block := "### Operator Directives\n\nBe env-agnostic."
	got := injectOperatorDirectives("BODY"+promptboundary.Boundary+"- cycle: 1\n", block)
	want := "BODY" + promptboundary.Boundary + block + "\n\n### Cycle facts\n- cycle: 1\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if bare := injectOperatorDirectives("BODY", block); !strings.HasPrefix(bare, "BODY"+promptboundary.Boundary) {
		t.Errorf("a prompt without a boundary must gain one after the body: %q", bare)
	}
}

func TestOperatorDirectivesComposeOrder(t *testing.T) {
	t.Parallel()
	withRules := injectRulesPrefix("BODY", "RULE TEXT")
	composed := injectOperatorDirectives(withRules, "## Operator Directives\n\nDIR")

	rules := strings.Index(composed, "## Rules")
	body := strings.Index(composed, "BODY")
	dir := strings.Index(composed, "## Operator Directives")
	if !(rules == 0 && rules < body && body < dir) {
		t.Fatalf("order must be rules<body<directives; got rules=%d body=%d dir=%d\n%s", rules, body, dir, composed)
	}
}

func TestLaunch_InjectsOperatorDirectives(t *testing.T) {
	fe := &fakeEngine{}
	_, err := withEngine(fe).Launch(context.Background(), core.BridgeRequest{
		CLI: "claude-tmux", Profile: "/p", Prompt: "PERSONA-BODY",
		Workspace: t.TempDir(), ArtifactPath: "/a.md", Agent: "build",
		OperatorDirectives: "## Operator Directives\n\nAlways env-agnostic.",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	got := fe.gotReq.Prompt
	di := strings.Index(got, "## Operator Directives")
	bi := strings.Index(got, "PERSONA-BODY")
	if di < 0 || !strings.Contains(got, "Always env-agnostic.") {
		t.Errorf("operator directives missing from launched prompt:\n%s", truncate(got, 300))
	}
	if di <= bi {
		t.Errorf("directives must follow the body; dir=%d body=%d", di, bi)
	}
}

func TestComposePrompt_OperatorDirectivesBelowBoundary(t *testing.T) {
	t.Parallel()
	body := "PERSONA" + promptboundary.Boundary + "- cycle: 1\n"
	a := composeFor(t, core.BridgeRequest{Prompt: body, OperatorDirectives: "## Operator Directives\n\nDIR A"})
	b := composeFor(t, core.BridgeRequest{Prompt: body, OperatorDirectives: "## Operator Directives\n\nDIR B"})
	none := composeFor(t, core.BridgeRequest{Prompt: body})
	if promptboundary.StaticPrefix(a) != promptboundary.StaticPrefix(b) || promptboundary.StaticPrefix(a) != promptboundary.StaticPrefix(none) {
		t.Fatalf("operator directives changed the static prefix:\n%q\n%q", promptboundary.StaticPrefix(a), promptboundary.StaticPrefix(b))
	}
	if !strings.Contains(a, promptboundary.Boundary+"## Operator Directives\n\nDIR A\n\n### Cycle facts\n- cycle: 1\n") {
		t.Errorf("directives not directly under the boundary:\n%s", a)
	}
}

func TestComposePrompt_CycleFactsStayUnderOwnHeadingWithDirectivesAndCorrection(t *testing.T) {
	t.Parallel()
	body := "PERSONA" + promptboundary.Boundary + "- cycle: 1\n"
	got := composeFor(t, core.BridgeRequest{
		Prompt: body, CorrectionDirective: "fix it",
		OperatorDirectives: "### Operator Directives\n\nDIR",
	})
	want := promptboundary.Boundary + "### Operator Directives\n\nDIR\n\n### Correction\n\nfix it\n\n### Cycle facts\n- cycle: 1\n"
	if !strings.Contains(got, want) {
		t.Errorf("sections under the boundary out of shape:\n%s", got)
	}
	if n := strings.Count(got, "### Cycle facts"); n != 1 {
		t.Errorf("cycle facts heading count=%d want 1", n)
	}
}

func TestComposePrompt_OperatorDirectivesBelowBoundaryWithoutMarker(t *testing.T) {
	t.Parallel()
	a := composeFor(t, core.BridgeRequest{Prompt: "PERSONA", OperatorDirectives: "DIR A"})
	b := composeFor(t, core.BridgeRequest{Prompt: "PERSONA", OperatorDirectives: "DIR B"})
	if promptboundary.StaticPrefix(a) != promptboundary.StaticPrefix(b) {
		t.Fatalf("directives leaked into the static prefix:\n%q\n%q", promptboundary.StaticPrefix(a), promptboundary.StaticPrefix(b))
	}
}

func TestLaunch_NoOperatorDirectives_WhenEmpty(t *testing.T) {
	fe := &fakeEngine{}
	_, err := withEngine(fe).Launch(context.Background(), core.BridgeRequest{
		CLI: "claude-tmux", Profile: "/p", Prompt: "BODY",
		Workspace: t.TempDir(), ArtifactPath: "/a.md", Agent: "build",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if strings.Contains(fe.gotReq.Prompt, "## Operator Directives") {
		t.Errorf("empty directives must produce no block:\n%s", truncate(fe.gotReq.Prompt, 300))
	}
}
