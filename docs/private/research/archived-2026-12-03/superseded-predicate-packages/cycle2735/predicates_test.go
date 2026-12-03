//go:build acs

package cycle2735

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var (
	builtOnce sync.Once
	builtBin  string
	builtDir  string
	builtErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	builtOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-c2735-bin-")
		if err != nil {
			builtErr = err
			return
		}
		builtDir = dir
		builtBin = filepath.Join(dir, "evolve")
		if _, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "build", "-o", builtBin, "./cmd/evolve"); err != nil || code != 0 {
			builtErr = fmt.Errorf("go build ./cmd/evolve exit=%d: %v\n%s", code, err, stderr)
		}
	})
	if builtErr != nil {
		t.Fatalf("cannot build the evolve binary: %v", builtErr)
	}
	return builtBin
}

type outcome struct {
	stdout, stderr string
	code           int
}

func runEvolve(t *testing.T, bin, workdir string, args ...string) outcome {
	t.Helper()
	argv := append([]string{"-i", "PATH=" + os.Getenv("PATH"), "HOME=" + workdir, "TMPDIR=" + workdir, bin}, args...)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(workdir, "env", argv...)
	return outcome{stdout: stdout, stderr: stderr, code: code}
}

type verbEntry struct {
	name, summary string
}

var helpLine = regexp.MustCompile(`^  (\S+)\s{2,}(\S.*)$`)

func listedVerbs(t *testing.T, bin, workdir string) []verbEntry {
	t.Helper()
	out := runEvolve(t, bin, workdir, "--help")
	if out.code != 0 {
		t.Fatalf("evolve --help exited %d: %s", out.code, out.stderr)
	}
	var verbs []verbEntry
	for _, line := range strings.Split(out.stdout, "\n") {
		if m := helpLine.FindStringSubmatch(line); m != nil {
			verbs = append(verbs, verbEntry{name: m[1], summary: strings.TrimSpace(m[2])})
		}
	}
	if len(verbs) < 100 {
		t.Fatalf("top-level help lists %d verbs, want the whole registry:\n%s", len(verbs), out.stdout)
	}
	return verbs
}

var subverbGroup = regexp.MustCompile(`[A-Za-z][\w-]*(?:\s*\|\s*[A-Za-z][\w-]*)+`)

func subverbsOf(summary string) []string {
	var subs []string
	for _, group := range subverbGroup.FindAllString(summary, -1) {
		for _, s := range strings.Split(group, "|") {
			subs = append(subs, strings.TrimSpace(s))
		}
	}
	return subs
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func helpFlagFailures(t *testing.T, flag string) []string {
	t.Helper()
	bin := evolveBinary(t)
	work := t.TempDir()
	var failures []string
	for _, v := range listedVerbs(t, bin, work) {
		out := runEvolve(t, bin, work, v.name, flag)
		switch {
		case out.code != 0:
			failures = append(failures, fmt.Sprintf("%s %s exited %d", v.name, flag, out.code))
		case !strings.Contains(out.stdout, v.name):
			failures = append(failures, fmt.Sprintf("%s %s printed no usage naming the verb on stdout", v.name, flag))
		}
	}
	return failures
}

func reportFailures(t *testing.T, what string, failures []string) {
	t.Helper()
	if len(failures) == 0 {
		return
	}
	shown := failures
	if len(shown) > 25 {
		shown = shown[:25]
	}
	t.Errorf("RED: %d verbs break %s; first %d:\n%s", len(failures), what, len(shown), strings.Join(shown, "\n"))
}

func TestC2735_001_EveryVerbAnswersDoubleDashHelpWithExitZeroAndUsage(t *testing.T) {
	reportFailures(t, "--help", helpFlagFailures(t, "--help"))
}

func TestC2735_002_EveryVerbAnswersShortHelpWithExitZeroAndUsage(t *testing.T) {
	reportFailures(t, "-h", helpFlagFailures(t, "-h"))
}

func TestC2735_003_VerbHelpPrintsTheSubverbsItsSummaryNames(t *testing.T) {
	bin := evolveBinary(t)
	work := t.TempDir()
	var failures []string
	checked := 0
	for _, v := range listedVerbs(t, bin, work) {
		subs := subverbsOf(v.summary)
		if len(subs) == 0 {
			continue
		}
		checked++
		out := runEvolve(t, bin, work, v.name, "--help")
		if out.code != 0 {
			failures = append(failures, fmt.Sprintf("%s --help exited %d", v.name, out.code))
			continue
		}
		for _, s := range subs {
			if !strings.Contains(out.stdout, s) {
				failures = append(failures, fmt.Sprintf("%s --help does not print the subverb %q", v.name, s))
			}
		}
	}
	if checked < 10 {
		t.Fatalf("only %d summaries name subverbs; the extraction is broken", checked)
	}
	reportFailures(t, "the subverb listing", failures)
}

func TestC2735_004_UnknownVerbWithHelpFlagIsStillRefused(t *testing.T) {
	bin := evolveBinary(t)
	work := t.TempDir()
	for _, flag := range []string{"--help", "-h"} {
		out := runEvolve(t, bin, work, "no-such-verb-c2735", flag)
		if out.code != 2 {
			t.Errorf("no-such-verb-c2735 %s exited %d, want 2", flag, out.code)
		}
		if !strings.Contains(out.stderr, "unknown command") {
			t.Errorf("no-such-verb-c2735 %s stderr lacks the unknown-command refusal: %q", flag, out.stderr)
		}
		if strings.TrimSpace(out.stdout) != "" {
			t.Errorf("no-such-verb-c2735 %s printed on stdout: %q", flag, out.stdout)
		}
	}
}

func TestC2735_005_HelpFlagNeverRunsTheVerb(t *testing.T) {
	bin := evolveBinary(t)
	work := t.TempDir()
	mutating := []string{"loop", "cycle", "fleet", "campaign", "ship", "wave", "rebuild", "install", "uninstall", "gc", "setup", "reset-sha", "sync-main", "worktree", "checkpoint"}
	for _, verb := range mutating {
		out := runEvolve(t, bin, work, verb, "--help")
		if out.code != 0 {
			t.Errorf("RED: %s --help exited %d, want 0", verb, out.code)
		}
	}
	if left := dirEntries(t, work); len(left) != 0 {
		t.Errorf("--help of a mutating verb left files behind: %v", left)
	}
}

func TestC2735_006_TopLevelHelpListsEveryRegisteredVerbOnce(t *testing.T) {
	bin := evolveBinary(t)
	work := t.TempDir()
	root := acsassert.GoModuleDir(t)
	raw, err := os.ReadFile(filepath.Join(root, "cmd", "evolve", "registry.go"))
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*\{Name: "([^"]+)"`).FindAllStringSubmatch(string(raw), -1) {
		registered[m[1]] = true
	}
	if len(registered) < 100 {
		t.Fatalf("parsed %d registered verbs from registry.go, want the whole table", len(registered))
	}
	listed := map[string]int{}
	for _, v := range listedVerbs(t, bin, work) {
		listed[v.name]++
	}
	for name := range registered {
		if listed[name] != 1 {
			t.Errorf("registered verb %q is listed %d times in evolve --help, want once", name, listed[name])
		}
	}
	for name := range listed {
		if !registered[name] {
			t.Errorf("evolve --help lists %q, which is not in the registry", name)
		}
	}
}

func TestC2735_007_RegistryTableTestsGuardTheHelpContract(t *testing.T) {
	root := acsassert.GoModuleDir(t)
	names := []string{"TestHelp_EveryRegisteredVerbHasATopLevelEntry", "TestHelp_EveryVerbAnswersHelpWithExitZero"}
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(root, "go", "test", "-count=1", "-v", "-run", "^("+strings.Join(names, "|")+")$", "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("RED: go test exit=%d err=%v\n%s%s", code, err, acsassert.OutputTail(stdout, 20), acsassert.OutputTail(stderr, 20))
	}
	for _, n := range names {
		if !strings.Contains(stdout, "--- PASS: "+n+" ") {
			t.Errorf("RED: %s did not run and pass; tail:\n%s", n, acsassert.OutputTail(stdout, 15))
		}
	}
}
