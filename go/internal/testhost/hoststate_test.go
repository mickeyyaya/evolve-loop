package testhost

import (
	"errors"
	"os"
	"strings"
	"testing"
)

type namedRecorder struct {
	recorder
}

func (namedRecorder) Name() string { return "TestOfTheHost" }

func TestParseGoEnv_ReadsTheTwoPathsAndRefusesOtherShapes(t *testing.T) {
	mod, file, err := parseGoEnv("/mod/cache\n/cfg/go/env\n")
	if err != nil || mod != "/mod/cache" || file != "/cfg/go/env" {
		t.Fatalf("parseGoEnv = %q, %q, %v", mod, file, err)
	}
	for _, bad := range []string{"", "/only/one\n", "a\nb\nc\n"} {
		if _, _, err := parseGoEnv(bad); err == nil {
			t.Errorf("parseGoEnv(%q) accepted a shape that is not two lines", bad)
		}
	}
}

func TestIsolation_AFailedStepReturnsTheCauseAndChangesNothing(t *testing.T) {
	boom := errors.New("boom")
	before := os.Getenv("HOME")
	for name, i := range map[string]isolation{
		"go env":    {goEnv: func() (string, string, error) { return "", "", boom }},
		"mkdirTemp": {goEnv: func() (string, string, error) { return "m", "e", nil }, mkdirTemp: func(string, string) (string, error) { return "", boom }},
	} {
		restore, err := i.isolate()
		if !errors.Is(err, boom) || restore != nil {
			t.Errorf("%s: err = %v, restore set = %v, want the cause and no restore", name, err, restore != nil)
		}
	}
	if os.Getenv("HOME") != before || privateHome != "" {
		t.Errorf("a failed isolation changed HOME to %q or recorded %q", os.Getenv("HOME"), privateHome)
	}
}

func TestIsolation_RestoreReportsAFailedRemovalAfterPuttingTheEnvironmentBack(t *testing.T) {
	boom := errors.New("boom")
	t.Setenv("GOCACHE", "/host/cache")
	i := isolation{
		goEnv:     func() (string, string, error) { return "/m", "/e", nil },
		mkdirTemp: func(string, string) (string, error) { return "/root", nil },
		removeAll: func(string) error { return boom },
	}
	restore, err := i.isolate()
	if err != nil {
		t.Fatal(err)
	}
	if err := restore(); !errors.Is(err, boom) {
		t.Errorf("restore = %v, want the removal failure", err)
	}
	if got := os.Getenv("GOCACHE"); got != "/host/cache" {
		t.Errorf("GOCACHE = %q after restore, want the host value", got)
	}
}

func TestIsolateHostState_GivesPrivatePathsKeepsTheToolPathsAndRestoresEveryKey(t *testing.T) {
	t.Setenv("GOCACHE", "/host/cache")
	t.Setenv("HOME", "/host/home")
	t.Setenv("GOMODCACHE", "/host/mod")
	if err := os.Unsetenv("GOENV"); err != nil {
		t.Fatal(err)
	}
	restore, err := IsolateHostState()
	if err != nil {
		t.Fatal(err)
	}
	cache, home := os.Getenv("GOCACHE"), os.Getenv("HOME")
	if cache == "/host/cache" || home == "/host/home" || !strings.Contains(cache, "evhoststate") || !strings.Contains(home, "evhoststate") {
		t.Errorf("paths not private: GOCACHE=%s HOME=%s", cache, home)
	}
	if got := os.Getenv("GOMODCACHE"); got != "/host/mod" {
		t.Errorf("GOMODCACHE = %q, want the host module cache kept", got)
	}
	if os.Getenv("GOENV") == "" {
		t.Error("GOENV not pinned: the go config would move with HOME")
	}
	nt := &namedRecorder{}
	var guarded StateT = nt
	RequirePrivateHostState(guarded)
	if nt.failed != "" {
		t.Errorf("an isolated process failed the guard: %s", nt.failed)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GOCACHE") != "/host/cache" || os.Getenv("HOME") != "/host/home" {
		t.Errorf("restore left GOCACHE=%s HOME=%s", os.Getenv("GOCACHE"), os.Getenv("HOME"))
	}
	if _, ok := os.LookupEnv("GOENV"); ok {
		t.Error("restore left GOENV set though the host had none")
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("restore left the private cache %s (%v)", cache, err)
	}
	nt = &namedRecorder{}
	RequirePrivateHostState(nt)
	if nt.failed == "" {
		t.Error("after restore the guard still passes the host state")
	}
}

func TestRequirePrivateHostState_NamesTheTestAndOnlyTheLeakedPaths(t *testing.T) {
	privateCache, privateHome = "/p/cache", "/p/home"
	t.Cleanup(func() { privateCache, privateHome = "", "" })
	t.Setenv("GOCACHE", "/h/cache")
	t.Setenv("HOME", "/p/home")
	nt := &namedRecorder{}
	RequirePrivateHostState(nt)
	for _, want := range []string{"TestOfTheHost", "GOCACHE=/h/cache"} {
		if !strings.Contains(nt.failed, want) {
			t.Errorf("message %q lacks %q", nt.failed, want)
		}
	}
	if strings.Contains(nt.failed, "/p/home") {
		t.Errorf("message %q names the private HOME", nt.failed)
	}
}

func TestRequirePrivateHostState_AnUnisolatedProcessLeaksBothAxesEvenWhenBothAreEmpty(t *testing.T) {
	t.Setenv("GOCACHE", "")
	t.Setenv("HOME", "")
	nt := &namedRecorder{}
	RequirePrivateHostState(nt)
	if !strings.Contains(nt.failed, "GOCACHE= HOME=") {
		t.Errorf("message %q does not name both axes", nt.failed)
	}
}

func TestGoToolPaths_ReportsAMissingGoTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, _, err := goToolPaths(); err == nil {
		t.Error("goToolPaths found no error with an empty PATH")
	}
}
