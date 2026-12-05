package ciparity

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"testing"
	"time"
)

func TestMissingComposedGates_FullNativeGateSet(t *testing.T) {
	t.Parallel()
	green := map[string]string{}
	for _, g := range RequiredComposedGates {
		green[g] = "pass"
	}
	if got := MissingComposedGates(green); got != nil {
		t.Fatalf("full green gate set must return nil, got %v", got)
	}

	failed := map[string]string{"compile": "pass", "test": "fail", "acs": "pass", "apicover": "pass"}
	if got := MissingComposedGates(failed); !reflect.DeepEqual(got, []string{"test"}) {
		t.Fatalf("test=fail must be reported missing, got %v", got)
	}

	partial := map[string]string{"compile": "pass"}
	if got := MissingComposedGates(partial); len(got) != len(RequiredComposedGates)-1 {
		t.Fatalf("subset gate map must report all absent gates, got %v", got)
	}

	if got := MissingComposedGates(nil); len(got) != len(RequiredComposedGates) {
		t.Fatalf("nil gate map must report the full required set, got %v", got)
	}
}

func TestGateStatuses_ProjectsStatusOnly(t *testing.T) {
	t.Parallel()
	outcomes := map[string]GateOutcome{
		"compile": {Status: "pass"},
		"test":    {Status: "fail", Tail: "boom"},
	}
	got := GateStatuses(outcomes)
	want := map[string]string{"compile": "pass", "test": "fail"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GateStatuses(%+v) = %v, want %v", outcomes, got, want)
	}
	if got := GateStatuses(nil); len(got) != 0 {
		t.Fatalf("GateStatuses(nil) = %v, want empty", got)
	}
}

func TestGateCause_FollowsPrecedenceOrder(t *testing.T) {
	t.Parallel()
	if TimeoutPanicPrefix != "panic: test timed out after " {
		t.Fatalf("TimeoutPanicPrefix = %q", TimeoutPanicPrefix)
	}
	deadlineCtx, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	exitErr := exec.Command("sh", "-c", "exit 1").Run()
	cases := []struct {
		name     string
		ctx      context.Context
		err      error
		timedOut bool
		want     string
	}{
		{"deadline", deadlineCtx, exitErr, false, CauseTimeout},
		{"cancelled", canceledCtx, exitErr, true, CauseCancelled},
		{"panic prefix", context.Background(), exitErr, true, CauseTimeout},
		{"exit", context.Background(), exitErr, false, CauseExit},
		{"start", context.Background(), errors.New("not found"), false, CauseStart},
	}
	for _, tc := range cases {
		if got := GateCause(tc.ctx, tc.err, tc.timedOut); got != tc.want {
			t.Errorf("%s: GateCause = %q, want %q", tc.name, got, tc.want)
		}
	}
	o := GateOutcome{Status: "fail", Cause: CauseTimeout}
	if o.Cause != CauseTimeout {
		t.Fatalf("GateOutcome.Cause = %q", o.Cause)
	}
}
