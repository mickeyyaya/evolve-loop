package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

type flakyFloor struct {
	mu        sync.Mutex
	redTier   string
	redCalls  int
	coverRuns int
	allRuns   []string
}

func (f *flakyFloor) run(_ context.Context, _ string, argv ...string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(argv, " ")
	f.allRuns = append(f.allRuns, line)
	if strings.Contains(line, f.redTier) {
		f.coverRuns++
		if f.coverRuns <= f.redCalls {
			return "--- FAIL: TestFlaky\nFAIL\tpkg/flaky\nmake: *** [test-integration] Error 1\n", 2, nil
		}
	}
	return "", 0, nil
}

func (f *flakyFloor) runs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.allRuns)
}

func redFloorJourney(t *testing.T, policyBody string, redCalls int) (*localJourney, *flakyFloor, string) {
	t.Helper()
	return redFloorJourneyAt(t, policyBody, "cover-changed", redCalls)
}

func redFloorJourneyAt(t *testing.T, policyBody, redTier string, redCalls int) (*localJourney, *flakyFloor, string) {
	t.Helper()
	j := newLocalJourney(t, policyBody)
	floor := &flakyFloor{redTier: redTier, redCalls: redCalls}
	j.env.Run = floor.run
	head := j.mainHead()
	ci := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard)
	if verdict, err := ci.Watch(context.Background(), integration.PR{Tip: head}); err != nil || (redCalls > 0) != (verdict == integration.Red) {
		t.Fatalf("seed floor of %s = %q, %v", head, verdict, err)
	}
	return j, floor, head
}

func TestIntegrationRerunOfARedMainAtLocalRunsTheRedTierAgainAndGoesGreen(t *testing.T) {
	t.Parallel()
	j, floor, head := redFloorJourney(t, localPolicy, 1)
	before := len(floor.runs())

	rc, out, errb := j.run("rerun")

	if rc != 0 || errb != "" {
		t.Fatalf("rerun rc=%d out=%q err=%q; want 0", rc, out, errb)
	}
	if want := head + " tier cover-changed green\n"; out != want {
		t.Errorf("out = %q, want the one line %q", out, want)
	}
	after := floor.runs()[before:]
	if len(after) == 0 || !strings.Contains(after[0], "cover-changed") {
		t.Errorf("the rerun must start at the red tier and skip the green ones: %v", after)
	}
	rec, coverage, err := j.env.localCI(integration.Repo{Dir: j.work.Dir, Git: integration.SysGit()}, j.work.Dir, io.Discard).Read(head)
	if err != nil || coverage != integration.Covers || rec.Verdict != integration.Green {
		t.Errorf("record = %+v, %v, %v; want green", rec, coverage, err)
	}
	if len(j.ghCalls) != 0 {
		t.Errorf("gh calls: %v", j.ghCalls)
	}
}

func TestIntegrationRerunNamesTheRedTierOfTheRecordInItsGreenLine(t *testing.T) {
	t.Parallel()
	j, _, head := redFloorJourneyAt(t, localPolicy, "cover-strict", 1)

	rc, out, errb := j.run("rerun")

	if rc != 0 || out != head+" tier cover-strict green\n" {
		t.Fatalf("rerun rc=%d out=%q err=%q; want 0 and the line that names the red tier cover-strict", rc, out, errb)
	}
}

func TestIntegrationRerunThatStaysRedExitsOneAndNamesTheTier(t *testing.T) {
	t.Parallel()
	j, _, head := redFloorJourney(t, localPolicy, 2)

	rc, out, errb := j.run("rerun", "--tip", head)

	if rc != exitRefused || out != head+" tier cover-changed red\n" {
		t.Fatalf("rerun rc=%d out=%q err=%q; want exit %d and the red line", rc, out, errb, exitRefused)
	}
}

func TestIntegrationRerunOfAGreenRecordPrintsGreenAndRunsNothing(t *testing.T) {
	t.Parallel()
	j, floor, head := redFloorJourney(t, localPolicy, 0)
	before := len(floor.runs())

	rc, out, errb := j.run("rerun")

	if rc != 0 || out != head+" is green; no tier ran\n" || errb != "" {
		t.Fatalf("rerun rc=%d out=%q err=%q; want 0 and the green line", rc, out, errb)
	}
	if got := len(floor.runs()); got != before {
		t.Errorf("a green record ran %d tiers", got-before)
	}
}

func TestIntegrationRerunWithNoRecordExitsTwoAndNamesTheBatchVerb(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)

	rc, out, errb := j.run("rerun")

	if rc != exitIO || out != "" || !strings.Contains(errb, "integration batch") || len(j.runs) != 0 {
		t.Fatalf("rerun rc=%d out=%q err=%q runs=%v; want exit %d, a message that names integration batch and no run", rc, out, errb, j.runs, exitIO)
	}
}

func TestIntegrationRerunTakesTheTipFromTheFlagAndNotFromMain(t *testing.T) {
	t.Parallel()
	j, _, _ := redFloorJourney(t, localPolicy, 0)
	j.pr(t, 1, "docs: a", "a.md", "a\n")
	other := strings.TrimSpace(j.work.Git("rev-parse", "pr-1"))

	rc, _, errb := j.run("rerun", "--tip", other)

	if rc != exitIO || !strings.Contains(errb, "integration batch") {
		t.Fatalf("rerun of a tip with no record rc=%d err=%q; want exit %d", rc, errb, exitIO)
	}
}

func TestIntegrationRerunAtGitHubRefusesAndNamesGhRunRerun(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, "")

	rc, out, errb := j.run("rerun")

	if rc != exitRefused || out != "" || !strings.Contains(errb, "gh run rerun --failed") || len(j.ghCalls) != 0 || len(j.runs) != 0 {
		t.Fatalf("rerun rc=%d out=%q err=%q gh=%v runs=%v; want exit %d, the gh command and no call", rc, out, errb, j.ghCalls, j.runs, exitRefused)
	}
}

func TestIntegrationRerunRefusesBadArgumentsAndPrintsUsage(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	for name, args := range map[string][]string{
		"an operand":      {"rerun", "extra"},
		"an unknown flag": {"rerun", "--bogus"},
		"a short tip":     {"rerun", "--tip", "abc"},
	} {
		rc, out, errb := j.run(args...)

		if rc != exitUsage || out != "" || !strings.Contains(errb, integrationRerunUsage) {
			t.Errorf("%s: rc=%d out=%q err=%q; want exit %d and the usage", name, rc, out, errb, exitUsage)
		}
	}
	if rc, out, _ := j.run("rerun", "--help"); rc != 0 || !strings.Contains(out, integrationRerunUsage) {
		t.Errorf("--help rc=%d out=%q", rc, out)
	}
}

func TestIntegrationRerunFailsOnACorruptPolicyAndAnAbsentRoot(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, `{"integration":`)
	if rc, out, errb := j.run("rerun"); rc != exitIO || out != "" || errb == "" {
		t.Errorf("corrupt policy rc=%d out=%q err=%q; want exit %d", rc, out, errb, exitIO)
	}
	if rc, _, errb := j.run("rerun", "--project-root", filepath.Join(t.TempDir(), "absent")); rc != exitIO || errb == "" {
		t.Errorf("absent root rc=%d err=%q; want exit %d", rc, errb, exitIO)
	}
}

func TestIntegrationRerunFailsOnARecordThatIsNotSound(t *testing.T) {
	t.Parallel()
	j, _, head := redFloorJourney(t, localPolicy, 1)
	if err := os.WriteFile(integration.VerdictPath(filepath.Join(j.work.Dir, ".evolve", localCIDir), head), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	rc, out, errb := j.run("rerun")

	if rc != exitIO || out != "" || !strings.Contains(errb, "not a sound") {
		t.Errorf("rc=%d out=%q err=%q; want exit %d and the unsound record", rc, out, errb, exitIO)
	}
}

func TestIntegrationRerunFailsWhenTheFloorHostFails(t *testing.T) {
	t.Parallel()
	j, _, _ := redFloorJourney(t, localPolicy, 1)
	j.env.Run = func(context.Context, string, ...string) (string, int, error) { return "", 0, errors.New("host down") }

	rc, out, errb := j.run("rerun")

	if rc != exitIO || out != "" || !strings.Contains(errb, "host down") {
		t.Errorf("rc=%d out=%q err=%q; want exit %d and the host failure", rc, out, errb, exitIO)
	}
}

func TestIntegrationRerunFailsWhenTheHubCannotBeListed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(localPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	env := integrationEnv{Git: integration.SysGit(), Root: root, Wave: "l1"}

	var out, errb strings.Builder
	rc := runIntegrationEnv(env, []string{"rerun"}, &out, &errb)

	if rc != exitIO || out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("rc=%d out=%q err=%q; want exit %d", rc, out.String(), errb.String(), exitIO)
	}
}

func TestIntegrationRerunFailsWhenLocalMainCannotBeRead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(localPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	env := integrationEnv{Git: integration.SysGit(), Root: root, Wave: "l1"}

	var out, errb strings.Builder
	rc := runIntegrationEnv(env, []string{"rerun"}, &out, &errb)

	if rc != exitIO || out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("rc=%d out=%q err=%q; want exit %d, because a root with no repository has no local main", rc, out.String(), errb.String(), exitIO)
	}
}

func TestMainRefusalAdviceNamesRerunAtLocalAndKeepsTheGitHubText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ source, want, absent string }{
		{"local", "evolve integration rerun", "rerun the failed job of main"},
		{"github", "rerun the failed job of main when the red is a flake", "evolve integration rerun"},
		{"", "rerun the failed job of main when the red is a flake", "evolve integration rerun"},
	} {
		var errb strings.Builder
		cliIO{stdout: io.Discard, stderr: &errb, mainSource: c.source}.fail(&integration.MainRefusal{SHA: "abcdef0123", Reason: "red"})

		got := errb.String()
		if !strings.Contains(got, c.want) || strings.Contains(got, c.absent) || !strings.Contains(got, mainRedFixFlag) {
			t.Errorf("source %q: stderr = %q, want %q, the fix flag and not %q", c.source, got, c.want, c.absent)
		}
	}
}

func TestIntegrationRerunSaysWhenTheRecordDoesNotCoverTheCurrentPack(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	head := j.mainHead()
	dir := filepath.Join(j.work.Dir, ".evolve", localCIDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"schema":"` + integration.LocalCISchema + `","commit":"` + head + `","profile":"batch","verdict":"green","tiers":[{"name":"repo-contract","green":true}]}`
	if err := os.WriteFile(integration.VerdictPath(dir, head), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	rc, out, errb := j.run("rerun")

	if rc == 0 || out != "" || !strings.Contains(errb, "does not cover the current pack") || !strings.Contains(errb, "evolve integration batch") {
		t.Fatalf("rerun rc=%d out=%q err=%q; want a failure that says the record does not cover the pack", rc, out, errb)
	}
}

func TestIntegrationBatchAtLocalOnARedMainAdvisesTheRerunVerb(t *testing.T) {
	t.Parallel()
	j, _, _ := redFloorJourney(t, localPolicy, 1)
	j.pr(t, 1, "docs: a", "a.md", "a\n")
	if rc, _, errb := j.run("record-pr", "--pr", "1", "--class", "docs-review"); rc != 0 {
		t.Fatal(errb)
	}

	rc, _, errb := j.run("batch")

	if rc != exitRefused || !strings.Contains(errb, "is not green") || !strings.Contains(errb, "evolve integration rerun") {
		t.Fatalf("batch rc=%d err=%q; want a refusal that names evolve integration rerun", rc, errb)
	}
}
