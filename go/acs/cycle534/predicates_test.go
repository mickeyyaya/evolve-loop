//go:build acs

package cycle534

import (
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/registry"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/scout"
	"github.com/mickeyyaya/evolve-loop/go/internal/promptboundary"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

type promptComposer interface {
	ComposePrompt(body string, req core.PhaseRequest) string
}

const staticBody = "STATIC AGENT BODY: persona + rules + skill text + tool defs"

func TestC534_001_StaticPrefixByteIdenticalAcrossCycles(t *testing.T) {
	root := acsassert.RepoRoot(t)
	factory, ok := registry.For("scout")
	if !ok {
		t.Fatal("scout phase is not registered")
	}
	pc, ok := factory(core.PhaseRequest{ProjectRoot: root}).(promptComposer)
	if !ok {
		t.Fatal("scout runner lacks the ComposePrompt seam")
	}
	reqA := core.PhaseRequest{Cycle: 100, GoalHash: "aaaa1111", ProjectRoot: root, Workspace: "/ws/cycle-100"}
	reqB := core.PhaseRequest{Cycle: 200, GoalHash: "bbbb2222", ProjectRoot: root, Workspace: "/ws/cycle-200"}
	prefixA := promptboundary.StaticPrefix(pc.ComposePrompt(staticBody, reqA))
	prefixB := promptboundary.StaticPrefix(pc.ComposePrompt(staticBody, reqB))
	if prefixA != staticBody || prefixB != staticBody {
		t.Errorf("static prefix must equal the body in both cycles; got %q and %q", prefixA, prefixB)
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
