package runner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func TestResolveDispatchPlan_TheLaunchRouterRefusesASeatWhoseOnlyCLILacksTheNeededCapability(t *testing.T) {
	root := writeFallbackProfile(t, "evolve-scout", "ollama-tmux", nil)
	path := filepath.Join(root, ".evolve", "profiles", "scout.json")
	body := `{"name":"evolve-scout","cli":"ollama-tmux","model_tier_default":"sonnet","needs":["edit"]}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write profile: %v", err)
	}
	orig := DefaultRouter
	t.Cleanup(func() { DefaultRouter = orig })
	DefaultRouter = nil

	_, resp, err := scoutRunner(nil).resolveDispatchPlan(core.PhaseRequest{ProjectRoot: root}, scoutPreparation(root))

	var capErr *cliroute.CapabilityError
	if !errors.Is(err, cliroute.ErrRefused) || !errors.As(err, &capErr) || capErr.Capability != "edit" || resp == nil {
		t.Fatalf("the launch router must judge capabilities with the bridge manifests: %v %+v", err, resp)
	}
}
