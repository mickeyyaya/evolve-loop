package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

var verbSubverbs = map[string][]string{
	"inbox":       {"list", "show", "rank", "add", "edit", "consume"},
	"wave":        {"next", "status", "supply", "watch", "note"},
	"agent":       {"run", "list", "capabilities"},
	"checkpoint":  {"save", "list", "restore", "prune"},
	"docs":        {"ste-lint", "index"},
	"cli-routing": strings.Fields("show check explain set unset init migrate"),
	"ledger":      {"verify", "tail"},
	"dossier":     {"verify", "show", "publish", "sweep"},
	"code":        {"callers", "api", "find", "map"},
	"guard":       {"ship", "phase", "role", "docdelete"},
}

func inIsolatedHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("EVOLVE_PROJECT_ROOT", home)
	t.Setenv("PATH", t.TempDir())
	before, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(home); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(before); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})
}

func dispatchHelpVerb(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	cmd := lookupCommand(args[0])
	if cmd == nil {
		t.Fatalf("the registry holds no verb %q", args[0])
	}
	var stdout, stderr bytes.Buffer
	rc := cmd.Run(args[1:], strings.NewReader(""), &stdout, &stderr)
	return rc, stdout.String(), stderr.String()
}

func dispatchUnknownVerb(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rc := dispatchWith(dispatchGate{open: unheldStore(t, "shadow")}, args, strings.NewReader(""), &stdout, &stderr)
	return rc, stdout.String(), stderr.String()
}

func TestHelpVerbs_TheTopLevelHelpListsEveryRegisteredVerbOnceThroughTheDispatcher(t *testing.T) {
	inIsolatedHome(t)
	for _, entry := range []string{"--help", "-h", "help"} {
		rc, out, errOut := dispatchHelpVerb(t, entry)
		if rc != 0 {
			t.Fatalf("evolve %s exit %d, want 0\n%s", entry, rc, errOut)
		}
		for _, c := range commands {
			if c.Successor != "" {
				if n := strings.Count(out, "\n  "+c.Name+" "); n != 0 {
					t.Errorf("evolve %s lists the hidden alias %q", entry, c.Name)
				}
				continue
			}
			if n := strings.Count(out, "\n  "+c.Name+" "); n != 1 {
				t.Errorf("evolve %s lists the verb %q %d times, want once", entry, c.Name, n)
			}
			if !strings.Contains(out, c.Summary) {
				t.Errorf("evolve %s lacks the summary of the verb %q", entry, c.Name)
			}
		}
	}
}

func TestHelpVerbs_EveryRegisteredVerbExitsZeroOnHelpAndPrintsItsName(t *testing.T) {
	inIsolatedHome(t)
	for _, c := range commands {
		for _, flag := range []string{"--help", "-h"} {
			rc, out, errOut := dispatchHelpVerb(t, c.Name, flag)
			if rc != 0 {
				t.Errorf("evolve %s %s exit %d, want 0\nstdout: %s\nstderr: %s", c.Name, flag, rc, out, errOut)
				continue
			}
			if !strings.Contains(out, c.Name) {
				t.Errorf("evolve %s %s printed no verb name on stdout:\n%s", c.Name, flag, out)
			}
		}
	}
}

func TestHelpVerbs_EveryVerbWithSubverbsPrintsThemOnHelp(t *testing.T) {
	inIsolatedHome(t)
	for verb, subs := range verbSubverbs {
		if lookupCommand(verb) == nil {
			t.Fatalf("the table names the verb %q, which the registry does not hold", verb)
		}
		for _, flag := range []string{"--help", "-h"} {
			rc, out, errOut := dispatchHelpVerb(t, verb, flag)
			if rc != 0 {
				t.Errorf("evolve %s %s exit %d, want 0\n%s", verb, flag, rc, errOut)
				continue
			}
			for _, sub := range subs {
				if !strings.Contains(out, sub) {
					t.Errorf("evolve %s %s does not print the subverb %q on stdout:\n%s", verb, flag, sub, out)
				}
			}
		}
	}
}

func TestHelpVerbs_AnUnknownVerbStillFailsOnHelp(t *testing.T) {
	inIsolatedHome(t)
	for _, flag := range []string{"--help", "-h"} {
		rc, out, errOut := dispatchUnknownVerb(t, "no-such-verb-for-help", flag)
		if rc == 0 {
			t.Errorf("evolve no-such-verb-for-help %s exit 0, want non-zero", flag)
		}
		if strings.Contains(out, "no-such-verb-for-help") {
			t.Errorf("an unknown verb printed help on stdout:\n%s", out)
		}
		if !strings.Contains(errOut, "unknown command") {
			t.Errorf("an unknown verb with %s must say it is unknown on stderr, got:\n%s", flag, errOut)
		}
	}
}

func TestHelpVerbs_VersionWithoutHelpStillPrintsTheVersion(t *testing.T) {
	inIsolatedHome(t)
	rc, out, _ := dispatchHelpVerb(t, "version")
	if rc != 0 || out == "" {
		t.Fatalf("evolve version exit %d stdout %q, want 0 and a version line", rc, out)
	}
	if strings.Contains(out, "Print build version") {
		t.Errorf("evolve version printed help instead of the version:\n%s", out)
	}
}
