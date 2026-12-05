package ciparity

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
)

const (
	TimeoutPanicPrefix = "panic: test timed out after "

	CauseExit      = "exit"
	CauseTimeout   = "timeout"
	CauseCancelled = "cancelled"
	CauseStart     = "start"
)

var RequiredComposedGates = []string{"compile", "test", "acs", "apicover"}

func MissingComposedGates(results map[string]string) []string {
	var missing []string
	for _, g := range RequiredComposedGates {
		if results[g] != "pass" {
			missing = append(missing, g)
		}
	}
	return missing
}

type GateOutcome struct {
	Status  string
	Cause   string
	Tail    string
	Reds    baseattr.Reds
	Elapsed time.Duration
	CPU     time.Duration
	LogPath string
}

func GateStatuses(results map[string]GateOutcome) map[string]string {
	statuses := make(map[string]string, len(results))
	for gate, outcome := range results {
		statuses[gate] = outcome.Status
	}
	return statuses
}

func GateCause(ctx context.Context, err error, timedOut bool) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return CauseTimeout
	case errors.Is(ctx.Err(), context.Canceled):
		return CauseCancelled
	case timedOut:
		return CauseTimeout
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return CauseExit
	}
	return CauseStart
}
