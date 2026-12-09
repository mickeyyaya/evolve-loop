package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchcred"
)

func credentiallessGate() dispatchGate {
	return dispatchGate{open: func() (dispatchcred.Store, error) {
		return dispatchcred.Store{}, errors.New("no dispatch credential")
	}}
}

type readVerbCall struct {
	name string
	args []string
}

func readVerbCalls(absentRoot string) []readVerbCall {
	return []readVerbCall{
		{"quality report with an absent root", []string{"quality", "report", "--scope", "wave", "--project-root", absentRoot}},
		{"wave latency with no root", []string{"wave", "latency"}},
		{"wave latency check with no root", []string{"wave", "latency", "--check"}},
		{"wave latency with an absent root", []string{"wave", "latency", "--project-root", absentRoot}},
		{"inbox claims with no root", []string{"inbox", "claims"}},
		{"inbox claims with an absent root", []string{"inbox", "claims", "--project-root", absentRoot}},
	}
}

func blankEvolveEnvironment(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if key, _, _ := strings.Cut(kv, "="); strings.HasPrefix(key, "EVOLVE_") {
			t.Setenv(key, "")
		}
	}
	t.Setenv("HOME", t.TempDir())
	useRealRootEvents(t)
}

func runReadVerbInTempCwd(t *testing.T, c readVerbCall) (cwd, stderr string) {
	t.Helper()
	blankEvolveEnvironment(t)
	cwd = t.TempDir()
	chdirForTest(t, cwd)
	var stdout, errOut bytes.Buffer
	dispatchWith(credentiallessGate(), c.args, strings.NewReader(""), &stdout, &errOut)
	return cwd, errOut.String()
}

func TestReadVerbs_WithoutTheDispatchCredentialLeaveNoEvolveDirectoryInTheWorkingDirectory(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "nowhere")
	for _, c := range readVerbCalls(absent) {
		t.Run(c.name, func(t *testing.T) {
			cwd, _ := runReadVerbInTempCwd(t, c)
			if _, err := os.Stat(filepath.Join(cwd, ".evolve")); err == nil {
				t.Errorf("%v created .evolve in the working directory %s, so a wrong directory now looks like a project", c.args, cwd)
			}
		})
	}
}

func TestReadVerbs_WithoutTheDispatchCredentialLeaveAnAbsentRootAbsent(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "nowhere")
	for _, c := range readVerbCalls(absent) {
		if !strings.Contains(strings.Join(c.args, " "), absent) {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			runReadVerbInTempCwd(t, c)
			if _, err := os.Stat(absent); err == nil {
				t.Errorf("%v created the absent root %s, so a wrong directory now looks like a project", c.args, absent)
			}
		})
	}
}

func TestReadVerbs_WithoutTheDispatchCredentialStillTellTheOperatorOnTheConsole(t *testing.T) {
	for _, c := range readVerbCalls(filepath.Join(t.TempDir(), "nowhere")) {
		t.Run(c.name, func(t *testing.T) {
			_, stderr := runReadVerbInTempCwd(t, c)
			if !strings.Contains(stderr, "ISOLATION_I3_VIOLATION") {
				t.Errorf("%v dropped the isolation violation from the console: %q", c.args, stderr)
			}
		})
	}
}

func TestReadVerbs_WithoutTheDispatchCredentialStillRecordTheViolationInARealProject(t *testing.T) {
	for _, c := range readVerbCalls(filepath.Join(t.TempDir(), "nowhere")) {
		t.Run(c.name, func(t *testing.T) {
			blankEvolveEnvironment(t)
			project := t.TempDir()
			if err := os.MkdirAll(filepath.Join(project, ".evolve"), 0o755); err != nil {
				t.Fatal(err)
			}
			chdirForTest(t, project)
			var stdout, stderr bytes.Buffer
			dispatchWith(credentiallessGate(), c.args, strings.NewReader(""), &stdout, &stderr)
			recorded, err := os.ReadDir(filepath.Join(project, ".evolve", "events", "ch", "isolation.violation"))
			if err != nil || len(recorded) == 0 {
				t.Errorf("%v left no isolation.violation record in an existing project .evolve (err %v)", c.args, err)
			}
		})
	}
}
