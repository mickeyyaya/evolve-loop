package commitgate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
)

type coverSeen struct {
	dir     string
	profile string
	existed bool
}

func coverChangedRun(t *testing.T, step CoverChangedStep) (*Result, *scriptRunner, string) {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")
	return runCoverChanged(t, root, "x.go\n", step)
}

func runCoverChanged(t *testing.T, root, changed string, step CoverChangedStep) (*Result, *scriptRunner, string) {
	t.Helper()
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier,code-reviewer"
	o.Env = os.Environ()
	o.CoverChanged = step
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: changed},
		{matchPrefix: "git diff HEAD", stdout: "diff\n", exit: 1},
	}}
	o.Runner = sr.run()
	return o.Run(context.Background()), sr, root
}

func TestRun_TheSeamReceivesTheMeasuredPackagesAndTheTagsOfTheTestRun(t *testing.T) {
	t.Parallel()
	var got CoverScope
	coverChangedRun(t, func(_ context.Context, s CoverScope) ([]string, error) {
		got = s
		return nil, nil
	})
	if !reflect.DeepEqual(got.Packages, []string{"./."}) || !reflect.DeepEqual(got.Tags, covchanged.DefaultTags) || got.Base != "HEAD" {
		t.Errorf("scope = %+v, want the measured package ./., the tags %v and the base HEAD", got, covchanged.DefaultTags)
	}
}

func TestRun_TwoModulesRecordCoverChangedOnlyWhenEachModuleWasMeasured(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, m := range []string{"a", "b"} {
		mustWrite(t, filepath.Join(root, m, "go.mod"), "module example.com/"+m+"\n\ngo 1.22\n")
		mustWrite(t, filepath.Join(root, m, "x.go"), "package x\n")
	}
	calls := 0
	res, _, _ := runCoverChanged(t, root, "a/x.go\nb/x.go\n", func(context.Context, CoverScope) ([]string, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("covchanged: read profile")
		}
		return nil, nil
	})
	if res.ExitCode != ExitPass || calls != 2 || slices.Contains(res.ChecksPassed, "go:cover-changed") {
		t.Fatalf("ExitCode = %d, calls = %d, checks %v; want a pass, two checks and no go:cover-changed", res.ExitCode, calls, res.ChecksPassed)
	}
}

func goTestCall(t *testing.T, sr *scriptRunner) string {
	t.Helper()
	for _, c := range sr.calls {
		if strings.HasPrefix(c, "go test") {
			return c
		}
	}
	t.Fatalf("no go test call in %v", sr.calls)
	return ""
}

func TestRun_AStagedFunctionBelowFullCoverageRefusesTheCommit(t *testing.T) {
	t.Parallel()
	const gap = "REFUSED x.go:3 x.F 50.0% (1/2)"
	var seen coverSeen
	res, sr, root := coverChangedRun(t, func(_ context.Context, s CoverScope) ([]string, error) {
		_, statErr := os.Stat(s.Profile)
		seen = coverSeen{dir: s.ModuleDir, profile: s.Profile, existed: statErr == nil}
		return []string{gap}, nil
	})
	if res.ExitCode != ExitFail || res.Attestation != nil {
		t.Fatalf("ExitCode = %d, attestation %v; want ExitFail and no attestation (%v)", res.ExitCode, res.Attestation, res.Logs)
	}
	if !strings.Contains(strings.Join(res.Logs, "\n"), gap) {
		t.Errorf("logs %v do not name the uncovered function %q", res.Logs, gap)
	}
	if seen.dir != root {
		t.Errorf("the coverage check ran in %q, want the module %q", seen.dir, root)
	}
	if want := "-coverprofile=" + seen.profile; !strings.Contains(goTestCall(t, sr), want) {
		t.Errorf("go test = %q, want it to write %q", goTestCall(t, sr), want)
	}
	if !strings.Contains(goTestCall(t, sr), "-tags integration") {
		t.Errorf("go test = %q, want the integration tag", goTestCall(t, sr))
	}
	if _, err := os.Stat(seen.profile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("profile %s left behind: %v", seen.profile, err)
	}
}

func TestRun_ACoverageReadFaultWarnsAndDoesNotRefuseTheCommit(t *testing.T) {
	t.Parallel()
	res, _, _ := coverChangedRun(t, func(context.Context, CoverScope) ([]string, error) {
		return nil, errors.New("covchanged: read profile: no such file")
	})
	logs := strings.Join(res.Logs, "\n")
	if res.ExitCode != ExitPass || !strings.Contains(logs, "warning: cover-changed") || !strings.Contains(logs, "read profile") {
		t.Fatalf("ExitCode = %d, logs %v; want ExitPass and a warning with the fault", res.ExitCode, res.Logs)
	}
	if slices.Contains(res.ChecksPassed, "go:cover-changed") {
		t.Errorf("checks %v record a coverage pass that did not run", res.ChecksPassed)
	}
}

func TestRun_ACleanCoverageCheckIsRecordedAsACheck(t *testing.T) {
	t.Parallel()
	res, _, _ := coverChangedRun(t, func(context.Context, CoverScope) ([]string, error) { return nil, nil })
	want := []string{"go:gofmt", "go:vet", "go:test", "go:cover-changed"}
	if res.ExitCode != ExitPass || !reflect.DeepEqual(res.ChecksPassed, want) {
		t.Fatalf("ExitCode = %d, checks %v, logs %v; want %v", res.ExitCode, res.ChecksPassed, res.Logs, want)
	}
}

func TestRun_NoCoverageSeamRunsGoTestWithoutAProfile(t *testing.T) {
	t.Parallel()
	res, sr, _ := coverChangedRun(t, nil)
	if call := goTestCall(t, sr); res.ExitCode != ExitPass || strings.Contains(call, "-coverprofile") || strings.Contains(call, "-tags") {
		t.Fatalf("ExitCode = %d, go test = %q; want a plain go test", res.ExitCode, call)
	}
}

func TestRun_AProfileThatCannotBeCreatedWarnsAndStillRunsTheTests(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "absent"))
	called := false
	res, sr, _ := coverChangedRun(t, func(context.Context, CoverScope) ([]string, error) {
		called = true
		return nil, nil
	})
	if res.ExitCode != ExitPass || called || !strings.Contains(strings.Join(res.Logs, "\n"), "warning: cover-changed: cannot create") {
		t.Fatalf("ExitCode = %d, called %v, logs %v; want ExitPass, no check and a warning", res.ExitCode, called, res.Logs)
	}
	if call := goTestCall(t, sr); strings.Contains(call, "-coverprofile") {
		t.Errorf("go test = %q, want no profile flag", call)
	}
}
