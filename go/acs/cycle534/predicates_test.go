//go:build acs

package cycle534

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/audit"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/build"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/debugger"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/intent"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/registry"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/retro"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/runner"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/scout"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/tdd"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/triage"
	"github.com/mickeyyaya/evolve-loop/go/internal/promptboundary"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

type promptComposer interface {
	ComposePrompt(body string, req core.PhaseRequest) string
}

const staticBody = "STATIC AGENT BODY: persona + rules + skill text + tool defs"

const minAuditedPhases = 7

func composers(t *testing.T) map[string]promptComposer {
	t.Helper()
	root := acsassert.RepoRoot(t)
	out := map[string]promptComposer{}
	for _, name := range registry.Names() {
		factory, ok := registry.For(name)
		if !ok {
			t.Fatalf("registry.Names() reported %q but registry.For(%q) missed it", name, name)
		}
		pr := factory(core.PhaseRequest{ProjectRoot: root})
		if pc, ok := pr.(promptComposer); ok {
			out[name] = pc
		}
	}
	if len(out) < minAuditedPhases {
		t.Fatalf("cache-stable audit covered only %d phases (%v); expected >= %d BaseRunner-based composers — the ComposePrompt seam is missing",
			len(out), slices.Sorted(maps.Keys(out)), minAuditedPhases)
	}
	return out
}

func TestC534_001_StaticPrefixByteIdenticalAcrossCycles(t *testing.T) {
	reqA := core.PhaseRequest{Cycle: 100, GoalHash: "aaaa1111", ProjectRoot: acsassert.RepoRoot(t), Workspace: "/ws/cycle-100"}
	reqB := core.PhaseRequest{Cycle: 200, GoalHash: "bbbb2222", ProjectRoot: acsassert.RepoRoot(t), Workspace: "/ws/cycle-200"}
	for name, pc := range composers(t) {
		prefixA := promptboundary.StaticPrefix(pc.ComposePrompt(staticBody, reqA))
		prefixB := promptboundary.StaticPrefix(pc.ComposePrompt(staticBody, reqB))
		if prefixA != prefixB {
			t.Errorf("phase %q: static prefix drifted between cycle 100 and cycle 200\n cycle100: %q\n cycle200: %q", name, prefixA, prefixB)
		}
		if prefixA != staticBody {
			t.Errorf("phase %q: static prefix must equal the agent body exactly (cache-stable); got %q, want %q", name, prefixA, staticBody)
		}
	}
}

func TestC534_002_DynamicTokensNeverInPrefix(t *testing.T) {
	const (
		cycleTok = "987654"
		goalTok  = "DYNGOALHASHSENTINEL"
		wsTok    = "/DYN/WORKSPACE/SENTINEL"
	)
	req := core.PhaseRequest{Cycle: 987654, GoalHash: goalTok, ProjectRoot: acsassert.RepoRoot(t), Workspace: wsTok}
	for name, pc := range composers(t) {
		prefix := promptboundary.StaticPrefix(pc.ComposePrompt(staticBody, req))
		for _, tok := range []string{cycleTok, goalTok, wsTok} {
			if strings.Contains(prefix, tok) {
				t.Errorf("phase %q: dynamic token %q leaked into the cache-stable prefix:\n%s", name, tok, prefix)
			}
		}
	}
}

func TestC534_003_GuardDetectsEarlyInjection(t *testing.T) {
	req := core.PhaseRequest{Cycle: 42, GoalHash: "cafe", ProjectRoot: acsassert.RepoRoot(t), Workspace: "/ws/42"}
	clean := runner.BaseCycleContext(staticBody, req)
	cleanPrefix := promptboundary.StaticPrefix(clean)
	mutated := "- cycle: 200\n" + clean
	mutatedPrefix := promptboundary.StaticPrefix(mutated)
	if mutatedPrefix == cleanPrefix {
		t.Fatalf("StaticPrefix is a tautology: an early-injected dynamic value produced the same prefix\n clean:   %q\n mutated: %q", cleanPrefix, mutatedPrefix)
	}
	if !strings.Contains(mutatedPrefix, "- cycle: 200") {
		t.Errorf("mutated prefix must retain the early-injected dynamic value; got %q", mutatedPrefix)
	}
}

func TestC534_004_EmptyBodyYieldsStableEmptyPrefix(t *testing.T) {
	reqA := core.PhaseRequest{Cycle: 1, GoalHash: "g1", ProjectRoot: "/p", Workspace: "/w1"}
	reqB := core.PhaseRequest{Cycle: 2, GoalHash: "g2", ProjectRoot: "/p", Workspace: "/w2"}
	prefixA := promptboundary.StaticPrefix(runner.BaseCycleContext("", reqA))
	prefixB := promptboundary.StaticPrefix(runner.BaseCycleContext("", reqB))
	if prefixA != "" {
		t.Errorf("empty body must yield an empty static prefix; got %q", prefixA)
	}
	if prefixA != prefixB {
		t.Errorf("empty-body prefix must be stable across cycles; cycle1=%q cycle2=%q", prefixA, prefixB)
	}
}

func TestC534_006_BridgeComposedPrefixByteIdenticalAcrossCycles(t *testing.T) {
	root := acsassert.RepoRoot(t)
	adapter := bridge.New()
	compose := func(name, directives, correction string, cycle int, pc promptComposer) string {
		req := core.PhaseRequest{Cycle: cycle, GoalHash: directives, ProjectRoot: root, Workspace: "/ws/" + directives}
		out, err := adapter.ComposePrompt(core.BridgeRequest{
			CLI: "claude-tmux", Profile: "/p", Agent: name,
			Workspace: "/ws/" + directives, ArtifactPath: "/ws/" + directives + "/report.md",
			Prompt:              pc.ComposePrompt(staticBody, req),
			OperatorDirectives:  "## Operator Directives\n\n" + directives,
			CorrectionDirective: correction,
		})
		if err != nil {
			t.Fatalf("phase %q: bridge ComposePrompt: %v", name, err)
		}
		return out.Prompt
	}
	for name, pc := range composers(t) {
		a := promptboundary.StaticPrefix(compose(name, "DIRECTIVES-CYCLE-100", "", 100, pc))
		b := promptboundary.StaticPrefix(compose(name, "DIRECTIVES-CYCLE-200", "fix it", 200, pc))
		if a != b {
			t.Errorf("phase %q: bridge-composed static prefix drifted between cycles\n cycle100: %q\n cycle200: %q", name, a, b)
		}
		if strings.Contains(a, "DIRECTIVES-CYCLE-100") {
			t.Errorf("phase %q: operator directives leaked above the cache boundary", name)
		}
	}
}

func TestC534_005_RunnerPackageVetClean(t *testing.T) {
	runnerPkg := filepath.Join(acsassert.RepoRoot(t), "go", "internal", "phases", "runner")
	_, stderr, code, err := acsassert.SubprocessOutput("go", "vet", runnerPkg)
	if err != nil {
		t.Fatalf("failed to launch go vet: %v", err)
	}
	if code != 0 {
		t.Errorf("go vet ./internal/phases/runner/... must be clean; exit=%d stderr:\n%s", code, stderr)
	}
}
