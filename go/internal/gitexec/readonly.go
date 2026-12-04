package gitexec

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const optionalLocksOff = "GIT_OPTIONAL_LOCKS=0"

func ReadOnly(dir string) Git {
	return Git{Dir: dir, Exec: withOptionalLocksOff(sysexec.DefaultRunner, os.Environ)}
}

func withOptionalLocksOff(run sysexec.RunFunc, baseEnv func() []string) sysexec.RunFunc {
	return func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if env == nil {
			env = baseEnv()
		}
		kept := make([]string, 0, len(env)+1)
		for _, kv := range env {
			if !strings.HasPrefix(kv, "GIT_OPTIONAL_LOCKS=") {
				kept = append(kept, kv)
			}
		}
		return run(ctx, name, dir, args, append(kept, optionalLocksOff), stdin, stdout, stderr)
	}
}
