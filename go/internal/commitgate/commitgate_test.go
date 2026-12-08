package commitgate

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/treestate"
)

var pinnedDiffHead = "git " + strings.Join(treestate.DiffArgs("HEAD"), " ")

func fixedClock() func() time.Time {
	t := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	return func() time.Time { return t }
}

type scriptRunner struct {
	rules []scriptRule
	calls []string
}

type scriptRule struct {
	matchPrefix string
	stdout      string
	exit        int
	err         error
}

func (s *scriptRunner) run() sysexec.RunFunc {
	return func(_ context.Context, name, _ string, args, _ []string, _ io.Reader, stdout, stderr io.Writer) (int, error) {
		cmd := strings.TrimSpace(name + " " + strings.Join(args, " "))
		s.calls = append(s.calls, cmd)
		for _, r := range s.rules {
			if strings.HasPrefix(cmd, r.matchPrefix) {
				if stdout != nil && r.stdout != "" {
					_, _ = io.WriteString(stdout, r.stdout)
				}
				return r.exit, r.err
			}
		}
		return 0, nil
	}
}

func baseOpts(root string, present ...string) Options {
	have := map[string]bool{}
	for _, t := range present {
		have[t] = true
	}
	return Options{
		RepoRoot:  root,
		ReviewDir: filepath.Join(root, "review-store"),
		Now:       fixedClock(),
		lookPath: func(tool string) (string, error) {
			if have[tool] {
				return "/usr/bin/" + tool, nil
			}
			return "", os.ErrNotExist
		},
	}
}

func TestDetectLangs_ExtensionMapping(t *testing.T) {
	t.Parallel()
	got := detectLangs([]string{
		"a.go", "b.py", "c.ts", "d.tsx", "e.js", "f.jsx", "g.mjs", "h.cjs", "i.rs",
		"README.md", "noext", "k.txt",
	})
	want := []string{"go", "js", "python", "rust", "ts"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("detectLangs = %v, want %v", got, want)
	}
}

func TestDetectLangs_Empty(t *testing.T) {
	t.Parallel()
	if got := detectLangs([]string{"x.md", "y"}); len(got) != 0 {
		t.Fatalf("want no langs, got %v", got)
	}
}

func TestReviewersSatisfied(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		reviewers string
		langs     []string
		want      bool
	}{
		{"simplify+general", "code-simplifier,code-reviewer", []string{"go"}, true},
		{"simplify+lang-reviewer", "code-simplifier,go-reviewer", []string{"go"}, true},
		{"ecc-prefix-stripped", "ecc:code-simplifier,ecc:go-reviewer", []string{"go"}, true},
		{"whitespace-stripped", "  code-simplifier , code-reviewer ", []string{"go"}, true},
		{"combined-capability", "code-review-simplify", []string{"go"}, true},
		{"refactor-as-simplify", "refactor,code-reviewer", []string{"python"}, true},
		{"missing-review", "code-simplifier", []string{"go"}, false},
		{"missing-simplify", "go-reviewer", []string{"go"}, false},
		{"wrong-lang-reviewer", "code-simplifier,go-reviewer", []string{"python"}, false},
		{"empty", "", []string{"go"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o := Options{Reviewers: tc.reviewers}
			res := &Result{}
			if got := o.reviewersSatisfied(tc.langs, res); got != tc.want {
				t.Fatalf("reviewersSatisfied(%q, %v) = %v, want %v", tc.reviewers, tc.langs, got, tc.want)
			}
		})
	}
}

func TestSplitReviewers_RawVerbatim(t *testing.T) {
	t.Parallel()
	got := splitReviewers("ecc:code-simplifier,,go-reviewer,")
	want := []string{"ecc:code-simplifier", "go-reviewer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitReviewers = %v, want %v", got, want)
	}
}

func TestRun_NoChangedFiles_ExitFail(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	o := baseOpts(root, "shasum")
	sr := &scriptRunner{rules: []scriptRule{{matchPrefix: "git diff --name-only HEAD", stdout: "\n  \n"}}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitFail {
		t.Fatalf("ExitCode = %d, want %d (%v)", res.ExitCode, ExitFail, res.Logs)
	}
}

func TestRun_ReviewerPreconditionFail_ExitFail(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier"
	sr := &scriptRunner{rules: []scriptRule{{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"}}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitFail {
		t.Fatalf("ExitCode = %d, want %d", res.ExitCode, ExitFail)
	}
	if !strings.Contains(strings.Join(res.Logs, "\n"), "missing required review capability") {
		t.Fatalf("expected DENY log, got %v", res.Logs)
	}
}

func TestRun_GoLanePass_WritesAttestation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")

	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier,go-reviewer"
	o.Env = os.Environ()
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"},
		{matchPrefix: pinnedDiffHead, stdout: "diff --git a/x.go b/x.go\n", exit: 1},
		{matchPrefix: "gofmt -s -l", stdout: ""},
		{matchPrefix: "go vet", exit: 0},
		{matchPrefix: "go test", exit: 0},
	}}
	o.Runner = sr.run()

	res := o.Run(context.Background())
	if res.ExitCode != ExitPass {
		t.Fatalf("ExitCode = %d, want %d (%v)", res.ExitCode, ExitPass, res.Logs)
	}
	if res.Attestation == nil {
		t.Fatal("expected an attestation on pass")
	}
	wantChecks := []string{"go:gofmt", "go:vet", "go:test"}
	if !reflect.DeepEqual(res.ChecksPassed, wantChecks) {
		t.Fatalf("ChecksPassed = %v, want %v", res.ChecksPassed, wantChecks)
	}
	if _, err := os.Stat(filepath.Join(root, ".commit-gate", "attestation.json")); err != nil {
		t.Fatalf("attestation not written: %v", err)
	}
	if !reflect.DeepEqual(res.Attestation.ReviewersRun, []string{"code-simplifier", "go-reviewer"}) {
		t.Fatalf("ReviewersRun = %v", res.Attestation.ReviewersRun)
	}
}

func TestRun_GeneralReviewerAlone_ExitPass(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier,code-reviewer"
	o.Env = os.Environ()
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"},
		{matchPrefix: pinnedDiffHead, stdout: "diff\n", exit: 1},
		{matchPrefix: "gofmt -s -l", stdout: ""},
		{matchPrefix: "go vet", exit: 0},
		{matchPrefix: "go test", exit: 0},
	}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitPass {
		t.Fatalf("ExitCode = %d, want %d (%v)", res.ExitCode, ExitPass, res.Logs)
	}
	if !reflect.DeepEqual(res.ChecksPassed, []string{"go:gofmt", "go:vet", "go:test"}) {
		t.Fatalf("ChecksPassed = %v, want [go:gofmt go:vet go:test]", res.ChecksPassed)
	}
}

func TestRun_EccPrefixedReviewer_ExitPass(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "ecc:code-simplifier,ecc:go-reviewer"
	o.Env = os.Environ()
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"},
		{matchPrefix: pinnedDiffHead, stdout: "diff\n", exit: 1},
		{matchPrefix: "gofmt -s -l", stdout: ""},
		{matchPrefix: "go vet", exit: 0},
		{matchPrefix: "go test", exit: 0},
	}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitPass {
		t.Fatalf("ExitCode = %d, want %d (%v)", res.ExitCode, ExitPass, res.Logs)
	}
	if !reflect.DeepEqual(res.ChecksPassed, []string{"go:gofmt", "go:vet", "go:test"}) {
		t.Fatalf("ChecksPassed = %v, want [go:gofmt go:vet go:test]", res.ChecksPassed)
	}
	if !reflect.DeepEqual(res.Attestation.ReviewersRun, []string{"ecc:code-simplifier", "ecc:go-reviewer"}) {
		t.Fatalf("ReviewersRun = %v, want raw ecc:-prefixed", res.Attestation.ReviewersRun)
	}
}

func TestRun_GofmtUnformatted_ExitFail(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier,go-reviewer"
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"},
		{matchPrefix: "gofmt -s -l", stdout: "x.go\n"},
	}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitFail {
		t.Fatalf("ExitCode = %d, want %d", res.ExitCode, ExitFail)
	}
}

func TestRun_AFailingGofmtFailsTheGoLane(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier,go-reviewer"
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"},
		{matchPrefix: "gofmt -s -l", stdout: "gofmt: signal: killed\n", exit: 2},
	}}
	o.Runner = sr.run()

	res := o.Run(context.Background())

	if res.ExitCode != ExitFail || slices.Contains(res.ChecksPassed, "go:gofmt") || res.Attestation != nil {
		t.Fatalf("ExitCode = %d checks = %v, want ExitFail with no go:gofmt: a gofmt that cannot run has not checked the format (%v)", res.ExitCode, res.ChecksPassed, res.Logs)
	}
	if logs := strings.Join(res.Logs, "\n"); !strings.Contains(logs, "could not check x.go") || !strings.Contains(logs, "signal: killed") {
		t.Errorf("the log names the file and gofmt's own error: %v", res.Logs)
	}
}

type runContextKey struct{}

func TestRun_ListsTheChangeUnderItsOwnContext(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(context.Background(), runContextKey{}, "run")
	var listedUnder any
	o := baseOpts(t.TempDir(), "shasum")
	o.Runner = func(ctx context.Context, name, _ string, args, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
		if name == "git" && strings.Join(args, " ") == "diff --name-only HEAD" {
			listedUnder = ctx.Value(runContextKey{})
		}
		return 0, nil
	}

	o.Run(ctx)

	if listedUnder != "run" {
		t.Errorf("git diff --name-only HEAD ran under %v, want Run's context so a cancelled gate stops listing", listedUnder)
	}
}

func TestRun_GolangciLintRecordedWhenPresent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "x.go"), "package x\n")
	o := baseOpts(root, "shasum", "go", "golangci-lint")
	o.Reviewers = "code-simplifier,go-reviewer"
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "x.go\n"},
		{matchPrefix: pinnedDiffHead, stdout: "diff\n", exit: 1},
		{matchPrefix: "gofmt -s -l", stdout: ""},
	}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitPass {
		t.Fatalf("ExitCode = %d, want %d (%v)", res.ExitCode, ExitPass, res.Logs)
	}
	want := []string{"go:gofmt", "go:vet", "go:golangci-lint", "go:test"}
	if !reflect.DeepEqual(res.ChecksPassed, want) {
		t.Fatalf("ChecksPassed = %v, want %v", res.ChecksPassed, want)
	}
}

func TestRun_AcsPackagesExcluded(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.22\n")
	mustWrite(t, filepath.Join(root, "acs", "predicate", "p.go"), "package predicate\n")
	o := baseOpts(root, "shasum", "go")
	o.Reviewers = "code-simplifier,go-reviewer"
	sr := &scriptRunner{rules: []scriptRule{
		{matchPrefix: "git diff --name-only HEAD", stdout: "acs/predicate/p.go\n"},
		{matchPrefix: pinnedDiffHead, stdout: "diff\n", exit: 1},
		{matchPrefix: "gofmt -s -l", stdout: ""},
	}}
	o.Runner = sr.run()
	res := o.Run(context.Background())
	if res.ExitCode != ExitPass {
		t.Fatalf("ExitCode = %d, want %d (%v)", res.ExitCode, ExitPass, res.Logs)
	}
	for _, c := range sr.calls {
		if strings.HasPrefix(c, "go vet") || strings.HasPrefix(c, "go test") {
			t.Fatalf("acs subpackage should be excluded, but ran: %q", c)
		}
	}
	if !reflect.DeepEqual(res.ChecksPassed, []string{"go:gofmt", "go:vet", "go:test"}) {
		t.Fatalf("ChecksPassed = %v, want [go:gofmt go:vet go:test]", res.ChecksPassed)
	}
}

func TestEnsureTool_ForceMissingSeam(t *testing.T) {
	t.Parallel()
	o := baseOpts(t.TempDir(), "ruff")
	o.ForceMissing = "ruff"
	res := &Result{}
	if code := o.ensureTool("ruff", "pip install ruff", "pip install ruff", res); code != ExitToolMissing {
		t.Fatalf("ensureTool with ForceMissing = %d, want %d", code, ExitToolMissing)
	}
}

func TestEnsureTool_TestInstallOK(t *testing.T) {
	t.Parallel()
	o := baseOpts(t.TempDir())
	o.TestInstall = "ok"
	res := &Result{}
	if code := o.ensureTool("ruff", "pip install ruff", "pip install ruff", res); code != ExitPass {
		t.Fatalf("ensureTool TestInstall=ok = %d, want %d", code, ExitPass)
	}
}

func TestEnsureTool_TestInstallFail(t *testing.T) {
	t.Parallel()
	o := baseOpts(t.TempDir())
	o.TestInstall = "fail"
	res := &Result{}
	if code := o.ensureTool("ruff", "pip install ruff", "pip install ruff", res); code != ExitToolMissing {
		t.Fatalf("ensureTool TestInstall=fail = %d, want %d", code, ExitToolMissing)
	}
}

func TestEnsureTool_NotAutoInstallable(t *testing.T) {
	t.Parallel()
	o := baseOpts(t.TempDir())
	res := &Result{}
	if code := o.ensureTool("go", "", "install Go", res); code != ExitToolMissing {
		t.Fatalf("ensureTool not-installable = %d, want %d", code, ExitToolMissing)
	}
}

func TestRun_AttestationStableBytes(t *testing.T) {
	t.Parallel()
	att := &Attestation{
		TreeStateSHA: "abc123",
		TS:           "2026-06-18T12:00:00Z",
		ChecksPassed: []string{"go:gofmt", "go:vet", "go:test"},
		ReviewersRun: []string{"code-simplifier", "go-reviewer"},
		Tool:         "shasum",
	}
	want := `{
  "tree_state_sha": "abc123",
  "ts": "2026-06-18T12:00:00Z",
  "checks_passed": ["go:gofmt","go:vet","go:test"],
  "reviewers_run": ["code-simplifier","go-reviewer"],
  "tool": "shasum"
}
`
	if got, err := att.Marshal(); err != nil || string(got) != want {
		t.Fatalf("Marshal mismatch (%v):\n--- got ---\n%q\n--- want ---\n%q", err, got, want)
	}
}

func TestRun_EmptyArraysMarshalInline(t *testing.T) {
	t.Parallel()
	att := &Attestation{TreeStateSHA: "z", TS: "t", Tool: "sha256sum"}
	want := `{
  "tree_state_sha": "z",
  "ts": "t",
  "checks_passed": [],
  "reviewers_run": [],
  "tool": "sha256sum"
}
`
	if got, err := att.Marshal(); err != nil || string(got) != want {
		t.Fatalf("empty-array Marshal mismatch (%v):\n%q", err, got)
	}
}

func TestAttestation_AWaiverIsWrittenOnlyWhenOneApplied(t *testing.T) {
	t.Parallel()
	att := &Attestation{TreeStateSHA: "z", TS: "t", ReviewWaiver: "comment-only", Tool: "shasum"}
	want := `{
  "tree_state_sha": "z",
  "ts": "t",
  "checks_passed": [],
  "reviewers_run": [],
  "review_waiver": "comment-only",
  "tool": "shasum"
}
`
	if got, err := att.Marshal(); err != nil || string(got) != want {
		t.Fatalf("waived Marshal mismatch (%v):\n%s", err, got)
	}
}

func TestAttestation_MarshalWritesValidJSONForAnyReviewerName(t *testing.T) {
	t.Parallel()
	att := &Attestation{
		TreeStateSHA: "abc123",
		TS:           "2026-06-18T12:00:00Z",
		ChecksPassed: []string{"go:gofmt"},
		ReviewersRun: []string{`say "hi"`, `back\slash`, "line\nbreak", "tab\there"},
		ReviewWaiver: commentOnlyWaiver,
		Tool:         "shasum",
	}

	raw, err := att.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	var got Attestation
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Marshal wrote invalid JSON (%v):\n%s", err, raw)
	}
	if !reflect.DeepEqual(got, *att) {
		t.Errorf("round trip = %+v, want %+v", got, *att)
	}
}

func TestRunner_TypeAliasSatisfiesSysexec(t *testing.T) {
	t.Parallel()
	var r Runner = sysexec.DefaultRunner
	var _ sysexec.RunFunc = r
	if r == nil {
		t.Fatal("Runner alias should hold DefaultRunner")
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
