package gateregistry

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/guards"
	"github.com/mickeyyaya/evolve-loop/go/internal/testdup"
)

func TestTestdupRatchet_TheBaselineIsAnAuthorityInputOnTheProtectedSurface(t *testing.T) {
	t.Parallel()
	want := gatecontract.Declared{Path: "go/" + testdup.BaselineRelPath, Class: gatecontract.ClassAuthority}

	entry := entryNamed(t, "testdup-ratchet")

	if !slices.Contains(entry.Inputs, want) {
		t.Errorf("inputs = %+v, want %+v: only the boundary prune writes the baseline", entry.Inputs, want)
	}
	if !guards.IsProtectedSurface(want.Path) || guards.ClassOf(want.Path) != guards.GateGuarantee {
		t.Errorf("%s is not a gate guarantee row of the protected surface, so a lane diff of it would pass", want.Path)
	}
}

func TestTestdupRatchet_ANewSiteOfABodyWithTwoBaselineSitesIsARedThatNamesTheSite(t *testing.T) {
	t.Parallel()
	root := fixtureNamed("testdup-ratchet").root(t)
	lay(t, root, fixtureNamed("testdup-ratchet").tree())
	lay(t, root, greenFiles["testdup-ratchet"])
	lay(t, root, map[string]string{"go/c/c_test.go": strings.Replace(dupHelper, "%s", "c", 1)})

	verdict, err := entryNamed(t, "testdup-ratchet").Run(context.Background(), gatecontract.Input{Root: root})

	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(verdict.Reds, "\n"); !strings.Contains(joined, "new site c/c_test.go:helper") {
		t.Errorf("reds = %q, want a red that names the third site c/c_test.go:helper", verdict.Reds)
	}
}
