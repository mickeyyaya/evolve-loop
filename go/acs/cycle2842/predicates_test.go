//go:build acs

package cycle2842

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/qualitypanel"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	builderScopeDir = "go/internal/widget"
	predicatePath   = "go/acs/cycle1/predicates_test.go"
)

func untouchedCheck(path string) qualitypanel.AcceptanceCheck {
	return qualitypanel.AcceptanceCheck{Path: path, Writer: "tdd", HandoffHash: "sha-at-handoff", AuditHash: "sha-at-handoff"}
}

func measure(checks ...qualitypanel.AcceptanceCheck) qualitypanel.HeldOutShareResult {
	return qualitypanel.MeasureHeldOutShare(qualitypanel.HeldOutShareInput{
		Checks: checks, BuilderScope: []string{builderScopeDir}, Window: "cycle", Source: "handoff-tdd-build.json", Cycle: 2842,
	})
}

func TestC2842_001_AChangedHashBetweenHandoffAndAuditIsNotHeldOut(t *testing.T) {
	rewritten := untouchedCheck(predicatePath)
	rewritten.AuditHash = "sha-after-builder-edit"
	if res := measure(rewritten); res.Held != 0 || res.Total != 1 {
		t.Errorf("a check whose hash changed counts as held out: held %d of %d, want 0 of 1", res.Held, res.Total)
	}
	if res := measure(untouchedCheck(predicatePath), rewritten); res.Held != 1 || res.Total != 2 {
		t.Errorf("one unchanged and one rewritten check: held %d of %d, want 1 of 2", res.Held, res.Total)
	}
	noHashAtHandoff := untouchedCheck(predicatePath)
	noHashAtHandoff.HandoffHash, noHashAtHandoff.AuditHash = "", ""
	if res := measure(noHashAtHandoff); res.Held != 0 {
		t.Errorf("two empty hashes compare equal and count as held out: held %d, want 0", res.Held)
	}
}

func TestC2842_002_ACheckInsideTheBuilderWriteScopeIsNotHeldOut(t *testing.T) {
	inside := untouchedCheck(builderScopeDir + "/widget_test.go")
	if res := measure(inside); res.Held != 0 || res.Total != 1 {
		t.Errorf("a check inside the builder scope counts as held out: held %d of %d, want 0 of 1", res.Held, res.Total)
	}
	writtenByBuilder := untouchedCheck(predicatePath)
	writtenByBuilder.Writer = "build"
	if res := measure(writtenByBuilder); res.Held != 0 {
		t.Errorf("a check the builder wrote counts as held out: held %d, want 0", res.Held)
	}
	sibling := untouchedCheck("go/internal/widgetry/widgetry_test.go")
	if res := measure(sibling); res.Held != 1 {
		t.Errorf("a sibling directory sharing a name prefix is wrongly in scope: held %d, want 1", res.Held)
	}
	traversal := untouchedCheck(builderScopeDir + "/../elsewhere/x_test.go")
	if res := measure(traversal); res.Held != 1 {
		t.Errorf("a dot-dot path that resolves outside the scope is wrongly in scope: held %d, want 1", res.Held)
	}
}

func TestC2842_003_TQ4StartsAtStageShadowWithTheRegisteredRowUnchanged(t *testing.T) {
	ix, ok := qualitypanel.Lookup("TQ4")
	if !ok {
		t.Fatal("TQ4 is not registered")
	}
	if ix.Name != "held-out share" || ix.Unit != "ratio" || ix.Direction != qualitypanel.HigherIsBetter || ix.Threshold != 0.50 || !ix.HasThreshold || !ix.Breachable || ix.NMin != 1 || ix.Baseline != "" {
		t.Errorf("the TQ4 registry row changed: %+v", ix)
	}
	reading := measure(untouchedCheck(predicatePath)).TQ4
	if reading.Index != "TQ4" {
		t.Fatalf("the measurement reports index %q, want TQ4", reading.Index)
	}
	if stage := qualitypanel.StageFor(reading.Index, nil); stage != qualitypanel.StageShadow {
		t.Errorf("TQ4 default stage = %q, want %q", stage, qualitypanel.StageShadow)
	}
}

func TestC2842_004_EveryFunctionOfHeldoutGoIsAtFullCoverage(t *testing.T) {
	module := acsassert.GoModuleDir(t)
	profile := filepath.Join(t.TempDir(), "cover.out")
	out, errOut, code, err := acsassert.SubprocessOutputIn(module, "go", "test", "-count=1", "-run", "HeldOut", "-coverprofile="+profile, "./internal/qualitypanel")
	if err != nil || code != 0 {
		t.Fatalf("go test exit=%d: %v\n%s", code, err, acsassert.OutputTail(out+errOut, 20))
	}
	if _, statErr := os.Stat(profile); statErr != nil {
		t.Fatalf("no coverage profile written: %v", statErr)
	}
	funcs, _, code, err := acsassert.SubprocessOutputIn(module, "go", "tool", "cover", "-func="+profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover exit=%d: %v", code, err)
	}
	listed := 0
	for _, line := range strings.Split(funcs, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.Contains(fields[0], "qualitypanel/heldout.go:") {
			continue
		}
		listed++
		if fields[len(fields)-1] != "100.0%" {
			t.Errorf("function below full coverage: %s", strings.Join(fields, " "))
		}
	}
	if listed == 0 {
		t.Errorf("the coverage report lists no function of heldout.go")
	}
}
