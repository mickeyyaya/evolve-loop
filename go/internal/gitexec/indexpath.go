package gitexec

import (
	"os"
	"path/filepath"
	"strings"
)

var absPath = filepath.Abs

func envValue(env []string, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v, true
		}
	}
	return "", false
}

func commandDir(dir string, args []string) (string, bool) {
	if i := SubcommandIndex(args); i >= 0 {
		args = args[:i]
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-C" && i+1 < len(args):
			i++
			if filepath.IsAbs(args[i]) {
				dir = args[i]
			} else {
				dir = filepath.Join(dir, args[i])
			}
		case strings.HasPrefix(a, "--git-dir"), strings.HasPrefix(a, "--work-tree"):
			return "", false
		case optionWithValue[a]:
			i++
		}
	}
	return dir, true
}

func resolveIndexPath(dir string, args, env []string) string {
	if _, ok := envValue(env, "GIT_INDEX_FILE"); ok {
		return ""
	}
	start, ok := commandDir(dir, args)
	if !ok {
		return ""
	}
	if start == "" {
		start = "."
	}
	abs, err := absPath(start)
	if err != nil {
		return ""
	}
	if v, ok := envValue(env, "GIT_DIR"); ok && v != "" {
		if !filepath.IsAbs(v) {
			v = filepath.Join(abs, v)
		}
		return filepath.Join(v, "index")
	}
	for d := abs; ; d = filepath.Dir(d) {
		if index := indexUnder(d); index != "" {
			return index
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

func indexUnder(d string) string {
	dotGit := filepath.Join(d, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return filepath.Join(dotGit, "index")
	}
	data, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
	if !ok {
		return ""
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(d, target)
	}
	return filepath.Join(target, "index")
}
