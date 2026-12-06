package ciparity

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
)

const (
	TimeoutPanicPrefix = "panic: test timed out after "

	CauseExit      = "exit"
	CauseTimeout   = "timeout"
	CauseCancelled = "cancelled"
	CauseStart     = "start"
	CauseEnv       = "env"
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

func IsMissingGoToolchainTail(tail string) bool {
	sawMissing := false
	for _, raw := range strings.Split(tail, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
		case isMissingGoToolLine(line):
			sawMissing = true
		case isBenignGoMakeLine(line):
		default:
			return false
		}
	}
	return sawMissing
}

func isMissingGoToolLine(line string) bool {
	if strings.HasPrefix(line, "fork/exec ") && strings.HasSuffix(line, ": no such file or directory") {
		bin := strings.TrimSuffix(strings.TrimPrefix(line, "fork/exec "), ": no such file or directory")
		return strings.Contains(bin, "/pkg/tool/") || strings.HasSuffix(bin, "/bin/go")
	}
	if strings.HasPrefix(line, "make:") || strings.HasPrefix(line, "make[") {
		return strings.Contains(strings.ToLower(line), ": go: no such file or directory")
	}
	return false
}

func isBenignGoMakeLine(line string) bool {
	switch {
	case strings.HasPrefix(line, "# "):
		return true
	case strings.HasPrefix(line, "FAIL\t") && (strings.HasSuffix(line, " [build failed]") || strings.HasSuffix(line, " [setup failed]")):
		return true
	case strings.HasPrefix(line, "make:") || strings.HasPrefix(line, "make["):
		return true
	case strings.HasPrefix(line, "go build ") || strings.HasPrefix(line, "go test ") || strings.HasPrefix(line, "go list ") || strings.HasPrefix(line, "go run "):
		return true
	}
	return false
}
