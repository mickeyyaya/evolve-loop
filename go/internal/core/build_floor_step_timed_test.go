package core

import (
	"context"
	"strconv"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func timedSteps(c *signalcenter.Center) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range c.Recent() {
		if e.Code == CodeBuildFloorStepTimed {
			out = append(out, e)
		}
	}
	return out
}

func TestFloorPass_EmitsOneTimedSignalForEachGoTestRun(t *testing.T) {
	in, runs, signals := newFloorRuns(t, floorSpec{
		policy:   singleRunPolicy("shadow", ""),
		changed:  map[string]string{"go/p/p.go": pinSource},
		plainRed: map[string]int{"./p": 1},
	})

	SuiteBuildFloorChecks(context.Background(), in)

	events := timedSteps(signals)
	if want := runs.coverCount() + len(runs.plain); len(events) != want || want != 3 {
		t.Fatalf("timed signals = %d, go test runs = %d (cover %d, plain %d); want one signal for each of the 3 runs", len(events), want, runs.coverCount(), len(runs.plain))
	}
	got := map[string]int{}
	for _, e := range events {
		got[e.Fields["step"]]++
		if _, err := strconv.Atoi(e.Fields["wall_ms"]); err != nil || e.Fields["packages"] == "" || e.Module != signalcenter.ModuleBuild {
			t.Errorf("event %+v lacks a numeric wall_ms, the packages or the build module", e)
		}
	}
	if got["cover"] != 1 || got["plain"] != 2 {
		t.Errorf("steps = %v, want one cover run and two plain runs (the first and its retake)", got)
	}
	if tags := events[0].Fields["tags"]; tags != "integration" {
		t.Errorf("the cover run names its tags; got %q", tags)
	}
}

func TestFloorPass_TheNamingRunOfAnEnforcedPackageIsTimedWithNoTags(t *testing.T) {
	in, _, signals := newFloorRuns(t, floorSpec{
		policy:  singleRunPolicy("off", ""),
		base:    map[string]string{"go/p/p.go": pinSource, "go/.apicover-enforce": "./p\n"},
		changed: map[string]string{"go/p/p.go": pinSource + "\nfunc B() int { return 2 }\n"},
	})

	SuiteBuildFloorChecks(context.Background(), in)

	events := timedSteps(signals)
	if len(events) != 1 || events[0].Fields["step"] != "naming" || events[0].Fields["tags"] != "" {
		t.Fatalf("timed signals = %+v, want one naming run with no tags", events)
	}
}
