package core

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func stubFloor(lines []string, during func()) BuildHandoffFloor {
	return BuildHandoffFloor{{Name: "stub", Run: func(context.Context, ReviewInput) []string {
		if during != nil {
			during()
		}
		return lines
	}}}
}

func TestBuildHandoffFloorReview_AContextThatEndsDuringTheFloorIsUnjudgedNotApproved(t *testing.T) {
	t.Parallel()
	in := ReviewInput{Phase: string(PhaseBuild)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	res := stubFloor(nil, cancel).Review(ctx, in)

	if res.Approve || !res.Retry || !strings.Contains(res.Reason, "unjudged") {
		t.Fatalf("a floor whose context died with no named failure = %+v, want unjudged and a retry", res)
	}
}

func TestBuildHandoffFloorReview_ALiveContextWithNoFailureStillApproves(t *testing.T) {
	t.Parallel()
	res := stubFloor(nil, nil).Review(context.Background(), ReviewInput{Phase: string(PhaseBuild)})
	if !res.Approve {
		t.Fatalf("a live context and no failure = %+v, want approval", res)
	}
}

func TestBuildHandoffFloorReview_ADeadContextKeepsTheFailureThatACheckNamed(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	res := stubFloor([]string{"lint: a.go:1 bad"}, cancel).Review(ctx, ReviewInput{Phase: string(PhaseBuild)})

	if res.Approve || !strings.Contains(res.Reason, "lint: a.go:1 bad") || strings.Contains(res.Reason, "unjudged") {
		t.Fatalf("a named failure on a dead context = %+v, want the failure line and no unjudged reason", res)
	}
}

func TestBuildHandoffFloorFailures_ADeadContextReturnsTheLinesUnchanged(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	in := ReviewInput{Phase: string(PhaseBuild)}

	if got := stubFloor([]string{"x", "y"}, nil).Failures(ctx, in); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("Failures on a dead context = %v, want the lines unchanged", got)
	}
	if got := stubFloor(nil, nil).Failures(ctx, in); len(got) != 0 {
		t.Errorf("Failures on a dead context with no line = %v, want none: the before-close caller keeps its result", got)
	}
}

func TestBuildHandoffFloorReview_AnotherPhaseIsNotJudgedByTheFloor(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if res := stubFloor(nil, nil).Review(ctx, ReviewInput{Phase: string(PhaseAudit)}); !res.Approve {
		t.Fatalf("the floor judges only the build phase: %+v", res)
	}
}
