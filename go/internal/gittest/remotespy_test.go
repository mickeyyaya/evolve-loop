package gittest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGuardRemote_RecordsAndFailsEachRemoteGitVerbAndEachGhCall(t *testing.T) {
	hub := NewLocalHub(t)
	guard := GuardRemote(t)
	t.Setenv("PATH", guard.Path())

	for _, verb := range []string{"fetch", "pull", "push", "ls-remote"} {
		out, err := exec.Command("git", "-C", hub.Plane, verb, "origin").CombinedOutput()
		if err == nil || !strings.Contains(string(out), "remote git command") {
			t.Errorf("git %s ran through the guard: err=%v out=%q; want the guard to fail it", verb, err, out)
		}
	}
	if err := exec.Command("gh", "pr", "list").Run(); err == nil {
		t.Error("gh ran through the guard; want it to fail")
	}

	want := []string{"git -C " + hub.Plane + " fetch origin", "git -C " + hub.Plane + " pull origin", "git -C " + hub.Plane + " push origin", "git -C " + hub.Plane + " ls-remote origin", "gh pr list"}
	if got := guard.Calls(); !slices.Equal(got, want) {
		t.Fatalf("Calls = %q, want %q", got, want)
	}
}

func TestGuardRemote_PassesLocalGitThroughAndRecordsNothing(t *testing.T) {
	hub := NewLocalHub(t)
	guard := GuardRemote(t)
	t.Setenv("PATH", guard.Path())

	out, err := exec.Command("git", "-C", hub.Plane, "rev-parse", "--abbrev-ref", "HEAD").Output()

	if err != nil || strings.TrimSpace(string(out)) != "main" {
		t.Fatalf("local git through the guard = %q, %v; want main", out, err)
	}
	if got := guard.Calls(); len(got) != 0 {
		t.Fatalf("Calls = %q, want none for a local command", got)
	}
}

func TestRemoteGuard_CallsIsEmptyBeforeAnyRemoteCommand(t *testing.T) {
	var guard *RemoteGuard = GuardRemote(t)

	if got := guard.Calls(); len(got) != 0 {
		t.Fatalf("Calls = %q, want none before any command", got)
	}
}

type fatalTB struct {
	testing.TB
	dir   string
	fatal string
}

type fatalStop struct{}

func (f *fatalTB) TempDir() string { return f.dir }

func (f *fatalTB) Fatalf(format string, args ...any) {
	f.fatal = fmt.Sprintf(format, args...)
	panic(fatalStop{})
}

func guardFatal(t *testing.T, dir string) (fatal string) {
	t.Helper()
	tb := &fatalTB{TB: t, dir: dir}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(fatalStop); !ok {
				panic(r)
			}
		}
		fatal = tb.fatal
	}()
	GuardRemote(tb)
	return ""
}

func TestGuardRemote_FailsLoudlyWhenGitIsNotOnThePath(t *testing.T) {
	t.Setenv("PATH", "")

	got := guardFatal(t, t.TempDir())

	if !strings.Contains(got, "git not on PATH") {
		t.Fatalf("fatal = %q; want the missing git named", got)
	}
}

func TestGuardRemote_FailsLoudlyWhenTheCallLogCannotBeCreated(t *testing.T) {
	got := guardFatal(t, filepath.Join(t.TempDir(), "absent"))

	if !strings.Contains(got, "create the call log") {
		t.Fatalf("fatal = %q; want the call log named", got)
	}
}

func TestGuardRemote_FailsLoudlyWhenAShimCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "git"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := guardFatal(t, dir)

	if !strings.Contains(got, "write the git shim") {
		t.Fatalf("fatal = %q; want the git shim named", got)
	}
}

func TestRemoteGuard_CallsReportsAnUnreadableLogInsteadOfNoCalls(t *testing.T) {
	guard := &RemoteGuard{log: filepath.Join(t.TempDir(), "absent.log")}

	got := guard.Calls()

	if len(got) != 1 || !strings.Contains(got[0], "the call log is unreadable") {
		t.Fatalf("Calls = %q; want one line that names the unreadable log", got)
	}
}

func TestLocalHub_HoldsTheBareStoreAndTwoDistinctWorktrees(t *testing.T) {
	var hub LocalHub = NewLocalHub(t)

	if hub.Plane == hub.Unit || hub.Bare.Dir == hub.Plane || hub.Bare.Dir == hub.Unit {
		t.Fatalf("hub paths are not distinct: bare %s, plane %s, unit %s", hub.Bare.Dir, hub.Plane, hub.Unit)
	}
}

func TestNewLocalHub_DeclaresLocalInTheHubAndHoldsMainInThePlane(t *testing.T) {
	hub := NewLocalHub(t)

	if got := hub.Bare.Git("config", "--local", "--get", "evolve.mainSource"); got != "local" {
		t.Fatalf("hub declaration = %q, want local", got)
	}
	if got := hub.Bare.Git("-C", hub.Plane, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
		t.Fatalf("plane branch = %q, want main", got)
	}
	if got := hub.Bare.Git("-C", hub.Unit, "rev-parse", "--abbrev-ref", "HEAD"); got != "console" {
		t.Fatalf("unit branch = %q, want console", got)
	}
}
