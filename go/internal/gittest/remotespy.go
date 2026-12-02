package gittest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	remoteGuardCode    = 97
	remoteGuardLogFile = "calls.log"
)

var remoteGuardVerbs = []string{"fetch", "pull", "push", "ls-remote", "clone"}

type RemoteGuard struct {
	log  string
	path string
}

func GuardRemote(tb testing.TB) *RemoteGuard {
	tb.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		tb.Fatalf("gittest: GuardRemote: git not on PATH: %v", err)
	}
	bin := tb.TempDir()
	log := filepath.Join(bin, remoteGuardLogFile)
	if err := os.WriteFile(log, nil, faultDataFileMode); err != nil {
		tb.Fatalf("gittest: GuardRemote: create the call log: %v", err)
	}
	for name, body := range map[string]string{"git": remoteGuardGitShim(realGit, log), "gh": remoteGuardGhShim(log)} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), faultShimFileMode); err != nil {
			tb.Fatalf("gittest: GuardRemote: write the %s shim: %v", name, err)
		}
	}
	return &RemoteGuard{log: log, path: bin + string(os.PathListSeparator) + getenv("PATH")}
}

func (g *RemoteGuard) Path() string {
	return g.path
}

func (g *RemoteGuard) Calls() []string {
	raw, err := os.ReadFile(g.log)
	if err != nil {
		return []string{"gittest: the call log is unreadable: " + err.Error()}
	}
	text := strings.TrimRight(string(raw), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func remoteGuardGitShim(realGit, log string) string {
	patterns := make([]string, len(remoteGuardVerbs))
	for i, verb := range remoteGuardVerbs {
		patterns[i] = shellQuote(verb)
	}
	return fmt.Sprintf(`#!/bin/sh
real=%s
verb=
skipnext=
for a in "$@"; do
  if [ -n "$skipnext" ]; then skipnext=; continue; fi
  case "$a" in
    %s) skipnext=1 ;;
    -*) ;;
    *) verb=$a; break ;;
  esac
done
case "$verb" in
  %s)
    echo "git $*" >> %s
    echo "fatal: gittest: a remote git command ran at the local main source" >&2
    exit %d ;;
esac
exec "$real" "$@"
`, shellQuote(realGit), globalArgOptions, strings.Join(patterns, "|"), shellQuote(log), remoteGuardCode)
}

func remoteGuardGhShim(log string) string {
	return fmt.Sprintf(`#!/bin/sh
echo "gh $*" >> %s
echo "gittest: a gh command ran at the local main source" >&2
exit %d
`, shellQuote(log), remoteGuardCode)
}
