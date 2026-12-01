package lanebudget

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestPool_TheDefaultLeavesTwoCPUsAndAFloorOfOne(t *testing.T) {
	t.Parallel()
	cases := []struct{ configured, cpus, want int }{
		{0, 14, 12},
		{0, 2, 1},
		{0, 1, 1},
		{8, 14, 8},
		{64, 64, 64},
	}
	for _, c := range cases {
		var warn strings.Builder
		if got := Pool(c.configured, c.cpus, &warn); got != c.want || warn.Len() != 0 {
			t.Errorf("Pool(%d, %d) = %d with warn %q, want %d and no warn", c.configured, c.cpus, got, warn.String(), c.want)
		}
	}
}

func TestPool_AValueAboveTheCPUCountBecomesTheCPUCountWithOneWarnLine(t *testing.T) {
	t.Parallel()
	var warn strings.Builder
	if got := Pool(64, 14, &warn); got != 14 {
		t.Errorf("Pool(64, 14) = %d, want 14", got)
	}
	if lines := strings.Count(warn.String(), "\n"); lines != 1 || !strings.Contains(warn.String(), "64") || !strings.Contains(warn.String(), "14") {
		t.Errorf("warn = %q, want one line that names 64 and 14", warn.String())
	}
}

func TestConsoleShare_IsHalfThePoolWithAFloorOfOne(t *testing.T) {
	t.Parallel()
	cases := []struct{ pool, console, cpus, want int }{
		{12, 0, 14, 6},
		{13, 0, 14, 6},
		{14, 0, 14, 7},
		{1, 0, 2, 1},
		{0, 0, 2, 1},
	}
	for _, c := range cases {
		if got := ConsoleShare(c.pool, c.console, c.cpus); got != c.want {
			t.Errorf("ConsoleShare(%d, %d, %d) = %d, want %d", c.pool, c.console, c.cpus, got, c.want)
		}
	}
}

func TestConsoleShare_ARolledBackValueGivesTheWholeHostAndIsClamped(t *testing.T) {
	t.Parallel()
	cases := []struct{ pool, console, cpus, want int }{
		{12, 14, 14, 14},
		{12, 64, 14, 14},
		{12, 3, 14, 3},
	}
	for _, c := range cases {
		if got := ConsoleShare(c.pool, c.console, c.cpus); got != c.want {
			t.Errorf("ConsoleShare(%d, %d, %d) = %d, want %d", c.pool, c.console, c.cpus, got, c.want)
		}
	}
}

func TestProcsFor_TheContextShareWinsAndTheLaneShareIsTheFallback(t *testing.T) {
	inLane(t, 14, "4")
	if got := ProcsFor(context.Background()); got != 3 {
		t.Errorf("ProcsFor with no k = %d, want the lane share 3", got)
	}
	ctx := WithProcs(context.Background(), 6)
	if got, ok := ProcsOf(ctx); got != 6 || !ok {
		t.Errorf("ProcsOf = %d, %v, want 6, true", got, ok)
	}
	if got := ProcsFor(ctx); got != 6 {
		t.Errorf("ProcsFor with k 6 = %d, want 6", got)
	}
	if got, ok := ProcsOf(context.Background()); got != 0 || ok {
		t.Errorf("ProcsOf of a bare context = %d, %v, want 0, false", got, ok)
	}
}

func TestRunner_AGoTestOfAContextWithKRunsAtK(t *testing.T) {
	inLane(t, 14, "4")
	var gotArgs, gotEnv []string
	run := Runner(func(_ context.Context, _, _ string, args, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		gotArgs, gotEnv = args, env
		return 0, nil
	})
	if _, err := run(WithProcs(context.Background(), 6), "go", "", []string{"test", "./p"}, []string{"A=1"}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotArgs, []string{"test", "-p", "6", "-parallel", "6", "./p"}) || !slices.Contains(gotEnv, "GOMAXPROCS=6") {
		t.Errorf("args %v env %v, want -p 6 -parallel 6 and GOMAXPROCS=6", gotArgs, gotEnv)
	}
	if _, err := run(context.Background(), "go", "", []string{"test", "./p"}, []string{"A=1"}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotArgs, []string{"test", "-p", "3", "-parallel", "3", "./p"}) || !slices.Contains(gotEnv, "GOMAXPROCS=3") {
		t.Errorf("args %v env %v, want the lane share 3 when the context holds no k", gotArgs, gotEnv)
	}
}
