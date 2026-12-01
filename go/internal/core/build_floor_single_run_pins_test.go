package core

import (
	"context"
	"slices"
	"strings"
	"testing"
)

var (
	singleRunPolicies = []string{"", "shadow", "enforce"}
	noCutPolicies     = []string{"", "shadow", "off"}
)

func singleRunPolicy(cover, singleRun string) string {
	if singleRun == "" {
		return `{"cover_changed":{"stage":"` + cover + `"}}`
	}
	return `{"cover_changed":{"stage":"` + cover + `","single_run":"` + singleRun + `"}}`
}

const pinSource = "package p\n\nfunc A() int { return 1 }\n"

func TestFloorPins_ARedCoverRunStillFailsAtItsStageAndItsPackagesKeepTheirPlainRuns(t *testing.T) {
	for _, stage := range singleRunPolicies {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:   singleRunPolicy("enforce", stage),
			changed:  map[string]string{"go/p/p.go": pinSource},
			coverRed: map[string]int{"./p": 9},
		})

		out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

		if !strings.Contains(out, "the tests of the changed packages fail under -tags integration") {
			t.Errorf("single_run %q: a red cover run must report at its stage; got %q", stage, out)
		}
		if got := runs.plainCount("./p"); got != 1 {
			t.Errorf("single_run %q: a package of a red cover run keeps its plain run; plain runs = %d, want 1", stage, got)
		}
		if got := runs.coverCount(); got != 2 {
			t.Errorf("single_run %q: a red cover run gets one serialized retake; cover runs = %d, want 2", stage, got)
		}
	}
}

func TestFloorPins_ARedPlainRunStillFailsTheFloorAfterItsRetake(t *testing.T) {
	for _, stage := range noCutPolicies {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:   singleRunPolicy("shadow", stage),
			changed:  map[string]string{"go/p/p.go": pinSource},
			plainRed: map[string]int{"./p": 9},
		})

		out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

		if !strings.Contains(out, "./p: unit tests FAIL") || !strings.Contains(out, "TestP") {
			t.Errorf("single_run %q: a red plain run fails the floor and names its test; got %q", stage, out)
		}
		if got := runs.plainCount("./p"); got != 2 {
			t.Errorf("single_run %q: a red plain run is retaken once; plain runs = %d, want 2", stage, got)
		}
	}
}

func TestFloorPins_ARedNewTestStillFailsAfterAGreenRetake(t *testing.T) {
	for _, stage := range noCutPolicies {
		in, runs, signals := newFloorRuns(t, floorSpec{
			policy: singleRunPolicy("shadow", stage),
			changed: map[string]string{
				"go/p/p.go":      pinSource,
				"go/p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) { _ = A() }\n",
			},
			plainRed: map[string]int{"./p": 1},
		})

		out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

		if !strings.Contains(out, "./p: unit tests FAIL") || len(newTestEvents(signals)) != 1 {
			t.Errorf("single_run %q: a red of a new test fails even when the retake is green; got %q, new-test signals %d", stage, out, len(newTestEvents(signals)))
		}
		if got := runs.plainCount("./p"); got != 2 {
			t.Errorf("single_run %q: the new-test red was run and retaken; plain runs = %d, want 2", stage, got)
		}
	}
}

func TestFloorPins_ADataFilePackageRunsPlainAndMakesNoCoverRun(t *testing.T) {
	for _, stage := range singleRunPolicies {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:  singleRunPolicy("enforce", stage),
			base:    map[string]string{"go/p/p.go": pinSource},
			changed: map[string]string{"go/p/testdata/case.json": "{}\n"},
		})

		out := SuiteBuildFloorChecks(context.Background(), in)

		if len(out) != 0 || runs.plainCount("./p") != 1 || runs.coverCount() != 0 {
			t.Errorf("single_run %q: a data-file package runs plain once with no cover run; failures %v, plain %d, cover %d", stage, out, runs.plainCount("./p"), runs.coverCount())
		}
	}
}

func TestFloorPins_AnEnvExclusivePackageRunsOnceUnderItsTagAndNeverPlain(t *testing.T) {
	for _, stage := range singleRunPolicies {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:  singleRunPolicy("shadow", stage),
			base:    map[string]string{"go/internal/bridge/b.go": "package bridge\n"},
			changed: map[string]string{"go/internal/bridge/b.go": "package bridge\n\nfunc B() int { return 1 }\n"},
		})

		SuiteBuildFloorChecks(context.Background(), in)

		if !slices.Equal(runs.cover, []string{"./internal/bridge|integration,notmux"}) || len(runs.plain) != 0 {
			t.Errorf("single_run %q: an env-exclusive package runs once under its tag; cover %v, plain %v", stage, runs.cover, runs.plain)
		}
	}
}

func TestFloorPins_StageOffKeepsThePlainRunAndMakesNoCoverRun(t *testing.T) {
	for _, stage := range singleRunPolicies {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:  singleRunPolicy("off", stage),
			changed: map[string]string{"go/p/p.go": pinSource},
		})

		SuiteBuildFloorChecks(context.Background(), in)

		if runs.plainCount("./p") != 1 || runs.coverCount() != 0 {
			t.Errorf("single_run %q: stage off keeps the plain run; plain %d, cover %d", stage, runs.plainCount("./p"), runs.coverCount())
		}
	}
}

func TestFloorPins_APlumbingFaultOfTheCoverRunStillJudgesThePlainTests(t *testing.T) {
	for _, stage := range singleRunPolicies {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:        singleRunPolicy("enforce", stage),
			changed:       map[string]string{"go/p/p.go": pinSource},
			plainRed:      map[string]int{"./p": 9},
			coverPlumbing: true,
		})

		out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

		if !strings.Contains(out, "TestP") || runs.plainCount("./p") < 1 {
			t.Errorf("single_run %q: a plumbing fault keeps the plain proof; failures %q, plain runs %d", stage, out, runs.plainCount("./p"))
		}
	}
}
