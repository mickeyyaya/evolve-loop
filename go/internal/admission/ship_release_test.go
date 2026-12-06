package admission_test

import (
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
)

func TestAdmit_ShipPhaseReleasesPackageHubAndFamilyCellsAndKeepsFinalDiffFiles(t *testing.T) {
	t.Parallel()
	var releases []admission.Release
	a := admitter(t, map[string]string{"textpkg": "touches go/internal/inboxrank"})
	a.OnRelease = func(r admission.Release) { releases = append(releases, r) }

	shipHeld := []admission.Holding{{
		Lane:      "fam-a",
		Todo:      todo("fam-a", "go/internal/inboxrank/a.go", "go/go.mod"),
		Phase:     admission.PhaseShip,
		FinalDiff: []string{"go/internal/inboxrank/a.go", " "},
	}}
	buildHeld := []admission.Holding{{
		Lane:  "fam-a",
		Todo:  todo("fam-a", "go/internal/inboxrank/a.go"),
		Phase: admission.PhaseBuild,
	}}

	admitted, waiting := a.Admit(buildHeld, []fleet.Todo{todo("b", "go/internal/inboxrank/b.go")}, 32)
	if len(admitted) != 0 || len(waiting) != 1 || waiting[0].BlockedBy != "fam-a" {
		t.Fatalf("build phase: admitted=%+v waiting=%+v, want b held by fam-a", admitted, waiting)
	}

	candidates := []fleet.Todo{
		todo("same-file", "go/internal/inboxrank/a.go"),
		todo("whole-dir", "go/internal/inboxrank"),
		todo("textpkg"),
		todo("fam-b", "go/internal/inboxrank/b.go", "go/go.sum"),
		todo("other", "go/internal/quotastate/q.go"),
	}
	admitted, waiting = a.Admit(shipHeld, candidates, 32)
	if got := ids(admitted); !reflect.DeepEqual(got, []string{"fam-b", "other"}) {
		t.Fatalf("ship phase admitted = %v, want [fam-b other]; waiting = %+v", got, waiting)
	}
	if got := ids(waiting); !reflect.DeepEqual(got, []string{"same-file", "whole-dir", "textpkg"}) {
		t.Fatalf("ship phase waiting = %v, want [same-file whole-dir textpkg]", got)
	}
	if len(releases) != 1 || releases[0].Holder != "fam-a" || releases[0].Todo != "fam-b" || !reflect.DeepEqual(releases[0].Cells, []string{"hub", "family:fam", "internal/inboxrank"}) {
		t.Fatalf("releases = %+v, want one release for fam-b freeing hub, family:fam, and internal/inboxrank", releases)
	}
}

func TestAdmit_ShipPhaseWithOptimisticRuleAndTextOnlyHubCandidate(t *testing.T) {
	t.Parallel()
	var releases []admission.Release
	a := admitter(t, map[string]string{"free-hub": "no package path"})
	a.Optimistic = true
	a.OnRelease = func(r admission.Release) { releases = append(releases, r) }

	held := []admission.Holding{{
		Lane:      "a",
		Todo:      todo("a", "go/internal/inboxrank/a.go"),
		Phase:     admission.PhaseShip,
		FinalDiff: []string{"go/internal/inboxrank/a.go"},
	}}
	admitted, waiting := a.Admit(held, []fleet.Todo{todo("free-hub"), todo("b", "go/internal/inboxrank/b.go")}, 32)
	if got := ids(admitted); !reflect.DeepEqual(got, []string{"free-hub", "b"}) || len(waiting) != 0 {
		t.Fatalf("admitted=%v waiting=%+v, want [free-hub b]", admitted, waiting)
	}
	if len(releases) != 1 || releases[0].Todo != "b" {
		t.Fatalf("releases = %+v, want release only for b", releases)
	}
}

func TestAdmit_ShipFinalDiffAndBuildFamilyHoldMarksFamilyHoldFalse(t *testing.T) {
	t.Parallel()
	a := admitter(t, nil)
	held := []admission.Holding{
		{Lane: "fam-a", Todo: todo("fam-a", "go/internal/inboxrank/a.go"), Phase: admission.PhaseShip, FinalDiff: []string{"go/internal/inboxrank/a.go"}},
		{Lane: "fam-x", Todo: todo("fam-x", "go/internal/quotastate/x.go"), Phase: admission.PhaseBuild},
	}
	_, waiting := a.Admit(held, []fleet.Todo{todo("fam-c", "go/internal/inboxrank/a.go")}, 32)
	if len(waiting) != 1 || waiting[0].BlockedBy != "fam-a" || waiting[0].FamilyHold {
		t.Fatalf("waiting = %+v, want fam-c blocked by fam-a with FamilyHold=false", waiting)
	}

	heldOrder := []admission.Holding{
		{Lane: "fam-x", Todo: todo("fam-x", "go/internal/quotastate/x.go"), Phase: admission.PhaseBuild},
		{Lane: "fam-a", Todo: todo("fam-a", "go/internal/inboxrank/a.go"), Phase: admission.PhaseShip, FinalDiff: []string{"go/internal/inboxrank/a.go"}},
	}
	_, waiting = a.Admit(heldOrder, []fleet.Todo{todo("fam-c", "go/internal/inboxrank/a.go")}, 32)
	if len(waiting) != 1 || waiting[0].BlockedBy != "fam-x" || waiting[0].FamilyHold {
		t.Fatalf("waiting = %+v, want FamilyHold=false because fam-a holds its final-diff file", waiting)
	}

	heldPureFamily := []admission.Holding{
		{Lane: "fam-x", Todo: todo("fam-x", "go/internal/quotastate/x.go"), Phase: admission.PhaseBuild},
		{Lane: "fam-a", Todo: todo("fam-a", "go/internal/inboxrank/a.go"), Phase: admission.PhaseShip, FinalDiff: []string{"go/internal/inboxrank/a.go"}},
	}
	_, waiting = a.Admit(heldPureFamily, []fleet.Todo{todo("fam-d", "go/internal/inboxrank/b.go")}, 32)
	if len(waiting) != 1 || waiting[0].BlockedBy != "fam-x" || !waiting[0].FamilyHold {
		t.Fatalf("waiting = %+v, want FamilyHold=true when ship holder does not conflict", waiting)
	}
}

func TestAdmit_ShipPhaseWithEmptyFinalDiffFailsClosedToBuildHold(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		diff []string
	}{
		{name: "nil", diff: nil},
		{name: "blank", diff: []string{" ", "\t"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var releases []admission.Release
			a := admitter(t, nil)
			a.OnRelease = func(r admission.Release) { releases = append(releases, r) }
			held := []admission.Holding{{
				Lane:      "fam-a",
				Todo:      todo("fam-a", "go/internal/inboxrank/a.go"),
				Phase:     admission.PhaseShip,
				FinalDiff: tc.diff,
			}}
			admitted, waiting := a.Admit(held, []fleet.Todo{todo("b", "go/internal/inboxrank/b.go")}, 32)
			if len(admitted) != 0 || len(waiting) != 1 || waiting[0].BlockedBy != "fam-a" || len(releases) != 0 {
				t.Fatalf("admitted=%+v waiting=%+v releases=%+v, want b held by fam-a with zero releases", admitted, waiting, releases)
			}
		})
	}
}
