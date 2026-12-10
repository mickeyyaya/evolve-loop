package gitexec

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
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

var readVerbs = map[string]bool{
	"diff": true, "status": true, "ls-files": true, "rev-parse": true,
	"merge-tree": true, "log": true, "show": true, "cat-file": true,
	"for-each-ref": true, "merge-base": true, "rev-list": true,
	"ls-tree": true, "describe": true, "name-rev": true,
}

var optionWithValue = map[string]bool{
	"-C": true, "-c": true, "--git-dir": true, "--work-tree": true,
	"--namespace": true, "--super-prefix": true, "--config-env": true,
}

func SubcommandIndex(args []string) int {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			return i
		}
		if optionWithValue[a] {
			i++
		}
	}
	return -1
}

func gitVerb(args []string) string {
	if i := SubcommandIndex(args); i >= 0 {
		return args[i]
	}
	return ""
}

func ReadVerbsLockFree(run sysexec.RunFunc) sysexec.RunFunc {
	return readVerbsLockFree(run, os.Environ)
}

func readVerbsLockFree(run sysexec.RunFunc, baseEnv func() []string) sysexec.RunFunc {
	if run == nil {
		return nil
	}
	off := withOptionalLocksOff(run, baseEnv)
	diff := scratchIndexDiff(off, baseEnv)
	return func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		switch verb := gitVerb(args); {
		case !readVerbs[verb]:
			return run(ctx, name, dir, args, env, stdin, stdout, stderr)
		case verb == "diff" && !slices.Contains(args, "--no-index") && !comparesIndexWithHead(args):
			return diff(ctx, name, dir, args, env, stdin, stdout, stderr)
		default:
			return off(ctx, name, dir, args, env, stdin, stdout, stderr)
		}
	}
}

func scratchIndexDiff(off sysexec.RunFunc, baseEnv func() []string) sysexec.RunFunc {
	return func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if env == nil {
			env = baseEnv()
		}
		index := resolveIndexPath(dir, args, env)
		if index == "" {
			return off(ctx, name, dir, args, env, stdin, stdout, stderr)
		}
		scratch, err := os.MkdirTemp("", "gitexec-diff-index-*")
		if err != nil {
			return off(ctx, name, dir, args, env, stdin, stdout, stderr)
		}
		defer func() { _ = os.RemoveAll(scratch) }()
		copyPath := filepath.Join(scratch, "index")
		if err := copyIndex(index, copyPath); err != nil {
			return off(ctx, name, dir, args, env, stdin, stdout, stderr)
		}
		return off(ctx, name, dir, args, slices.Concat(env, []string{"GIT_INDEX_FILE=" + copyPath}), stdin, stdout, stderr)
	}
}

func comparesIndexWithHead(args []string) bool {
	return slices.Contains(args, "--cached") || slices.Contains(args, "--staged")
}
