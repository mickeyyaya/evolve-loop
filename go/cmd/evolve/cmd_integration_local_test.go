package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type localJourney struct {
	*trainJourney
	mu       sync.Mutex
	ghCalls  []string
	runs     []string
	events   []signalcenter.Event
	keyRuns  [][]baseattr.Key
	keyRed   []baseattr.Key
	keyErr   error
	gitCalls []string
}

func (j *localJourney) keyRun(_ string, _ io.Writer) selfheal.KeyRun {
	return func(_ context.Context, _ string, reds baseattr.Reds) ([]baseattr.Key, error) {
		j.mu.Lock()
		defer j.mu.Unlock()
		j.keyRuns = append(j.keyRuns, slices.Clone(reds.Keys))
		return slices.Clone(j.keyRed), j.keyErr
	}
}

func (j *localJourney) emit(_ string, _ io.Writer, e signalcenter.Event) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.events = append(j.events, e)
}

func (j *localJourney) codes() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	codes := []string{}
	for _, e := range j.events {
		codes = append(codes, string(e.Code))
	}
	return codes
}

func newLocalJourney(t *testing.T, policyBody string) *localJourney {
	t.Helper()
	work := gittest.Fixture(t)
	work.Write("shared.md", "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n")
	work.Git("add", ".")
	work.Git("commit", "-q", "-m", "base")
	if policyBody != "" {
		path := filepath.Join(work.Dir, ".evolve", "policy.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(policyBody), 0o644); err != nil {
			t.Fatal(err)
		}
		declareHubLocalWhenPolicyIs(t, work.Dir, policyBody)
	}
	j := &localJourney{trainJourney: &trainJourney{work: work}}
	j.env = integrationEnv{
		Gh: func(_ context.Context, _ string, args ...string) (string, int, error) {
			j.mu.Lock()
			defer j.mu.Unlock()
			j.ghCalls = append(j.ghCalls, strings.Join(args, " "))
			return "", 0, nil
		},
		Git: func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
			j.mu.Lock()
			j.gitCalls = append(j.gitCalls, strings.Join(args, " "))
			j.mu.Unlock()
			return integration.SysGit()(ctx, dir, stdin, args...)
		},
		Root:   work.Dir,
		Wave:   "l1",
		Emit:   j.emit,
		KeyRun: j.keyRun,
		Run: func(_ context.Context, dir string, argv ...string) (string, int, error) {
			j.mu.Lock()
			defer j.mu.Unlock()
			j.runs = append(j.runs, strings.Join(argv, " "))
			return "", 0, nil
		},
	}
	return j
}

const localPolicy = `{"integration":{"main_source":"local"}}`

func (j *localJourney) branch(t *testing.T, name, message, file, body string) {
	t.Helper()
	j.work.Git("checkout", "-q", "-b", name, "main")
	j.work.Write(file, body)
	j.work.Git("add", file)
	j.work.Git("commit", "-q", "-m", message)
	j.work.Git("checkout", "-q", "main")
}

func (j *localJourney) pr(t *testing.T, n int, message, file, body string) {
	t.Helper()
	name := "pr-" + strconv.Itoa(n)
	j.branch(t, name, message, file, body)
	j.work.Git("update-ref", "refs/evolve/pr/"+strconv.Itoa(n), name)
}

func (j *localJourney) mainHead() string {
	return strings.TrimSpace(j.work.Git("rev-parse", "refs/heads/main"))
}

func TestRecordBranchWritesBranchKeyedRecord(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.branch(t, "cl/unit", "docs: a unit", "unit.md", "unit\n")

	rc, out, errb := j.run("record", "--branch", "cl/unit", "--class", "docs-review")

	if rc != 0 || !strings.HasPrefix(out, "recorded branch cl/unit: ") {
		t.Fatalf("record rc=%d out=%q err=%q", rc, out, errb)
	}
	rec, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef("cl/unit"))
	if !ok || rec.Source != integration.SourceConsoleBranch || rec.PR != 0 || rec.Branch != "cl/unit" || rec.Audit.Class != "docs-review" {
		t.Fatalf("record = %+v, %v; want a branch-keyed record with no PR number", rec, ok)
	}
	if want := strings.TrimSpace(j.work.Git("rev-parse", "cl/unit")); len(rec.Commits) != 1 || rec.Commits[0].SHA != want {
		t.Errorf("commits = %+v, want the one commit %s", rec.Commits, want)
	}
	if len(j.ghCalls) != 0 {
		t.Errorf("the record made gh calls: %v", j.ghCalls)
	}
}

func TestRecordBranchRefusesAMergeCommit(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.branch(t, "cl/left", "docs: left", "left.md", "l\n")
	j.work.Git("checkout", "-q", "-b", "cl/merged", "main")
	j.work.Write("right.md", "r\n")
	j.work.Git("add", "right.md")
	j.work.Git("commit", "-q", "-m", "docs: right")
	j.work.Git("merge", "-q", "--no-ff", "-m", "merge", "cl/left")
	j.work.Git("checkout", "-q", "main")

	rc, out, errb := j.run("record", "--branch", "cl/merged", "--class", "docs-review")

	if rc != exitRefused || out != "" || !strings.Contains(errb, "branch cl/merged") || !strings.Contains(errb, "is a merge of") {
		t.Fatalf("rc=%d out=%q err=%q; want a refusal that names the branch and the merge", rc, out, errb)
	}
	if _, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef("cl/merged")); ok {
		t.Error("a refusal left a record")
	}
}

func TestRecordBranchRefusesTheGitHubSourceAndBadArguments(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, "")
	j.branch(t, "cl/unit", "docs: a unit", "unit.md", "unit\n")
	cases := []struct {
		name string
		args []string
		rc   int
		want string
	}{
		{"github source", []string{"record", "--branch", "cl/unit", "--class", "docs-review"}, exitRefused, "integration.main_source is github"},
		{"no branch", []string{"record", "--class", "docs-review"}, exitUsage, "--branch must name a branch"},
		{"neither reviewed nor class", []string{"record", "--branch", "cl/unit"}, exitUsage, "exactly one of --reviewed and --class"},
		{"both", []string{"record", "--branch", "cl/unit", "--reviewed", "--class", "docs-review"}, exitUsage, "exactly one of --reviewed and --class"},
		{"an operand", []string{"record", "--branch", "cl/unit", "--class", "docs-review", "extra"}, exitUsage, `unexpected operand "extra"`},
		{"an unknown flag", []string{"record", "--bogus"}, exitUsage, "usage: evolve integration record --branch"},
	}
	for _, c := range cases {
		rc, _, errb := j.run(c.args...)
		if rc != c.rc || !strings.Contains(errb, c.want) {
			t.Errorf("%s: rc=%d err=%q, want %d and %q", c.name, rc, errb, c.rc, c.want)
		}
	}
	if rc, out, _ := j.run("record", "--help"); rc != 0 || !strings.Contains(out, integrationRecordBranchUsage) {
		t.Errorf("--help rc=%d out=%q", rc, out)
	}
}

func TestRecordBranchReviewedFailsLoudlyWhenThereIsNoReviewStore(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.branch(t, "cl/unit", "feat: a unit", "unit.go", "package unit\n")

	rc, _, errb := j.run("record", "--branch", "cl/unit", "--reviewed")

	if rc != exitRefused || !strings.Contains(errb, "branch cl/unit") || !strings.Contains(errb, "no review record") {
		t.Fatalf("rc=%d err=%q; want the refusal that no review record exists", rc, errb)
	}
}

func TestIntegrationBatchLocalJourney(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.pr(t, 1, "docs: a\n\nCloses-Inbox: item-a", "a.md", "a\n")
	j.branch(t, "cl/two", "docs: b", "b.md", "b\n")
	if rc, _, errb := j.run("record-pr", "--pr", "1", "--class", "docs-review"); rc != 0 {
		t.Fatalf("record-pr: rc=%d %s", rc, errb)
	}
	if rc, _, errb := j.run("record", "--branch", "cl/two", "--class", "docs-review"); rc != 0 {
		t.Fatalf("record: rc=%d %s", rc, errb)
	}
	before := j.mainHead()

	rc, out, errb := j.run("batch", "--dry-run")
	if rc != 0 || !strings.Contains(out, "batch: 2 PRs") || !strings.Contains(out, "CI pending") || j.mainHead() != before {
		t.Fatalf("dry run rc=%d out=%q err=%q; want a plan of two with the base pending and main unmoved", rc, out, errb)
	}

	rc, out, errb = j.run("batch")

	if rc != 0 {
		t.Fatalf("batch rc=%d out=%q err=%q; want 0", rc, out, errb)
	}
	if len(j.ghCalls) != 0 {
		t.Errorf("the local batch made %d gh calls: %v", len(j.ghCalls), j.ghCalls)
	}
	after := j.mainHead()
	if after == before || strings.TrimSpace(j.work.Git("rev-list", "--count", before+".."+after)) != "2" || strings.TrimSpace(j.work.Git("merge-base", before, after)) != before {
		t.Fatalf("main must move by one fast-forward of two composed commits: %s -> %s", before, after)
	}
	log := j.work.Git("log", "--format=%B", before+".."+after)
	for _, want := range []string{"Source-PR: #1", "Source-Branch: cl/two", "Closes-Inbox: item-a"} {
		if !strings.Contains(log, want) {
			t.Errorf("the composed commits lack %q:\n%s", want, log)
		}
	}
	for _, f := range []string{"a.md", "b.md"} {
		if _, err := os.Stat(filepath.Join(j.work.Dir, f)); err != nil {
			t.Errorf("the plane did not get %s: the fast-forward must move the files too", f)
		}
	}
	for _, ref := range []int{1, integration.BranchRef("cl/two")} {
		rec, ok := integration.FindConsoleRecord(j.work.Dir, ref)
		if !ok || !rec.LandedLocal() || rec.Landed.Main != after {
			t.Errorf("record %d = %+v, %v; want landed_local at main %s", ref, rec, ok, after)
		}
	}
	if !strings.Contains(out, "landed: ") || !slices.ContainsFunc(j.runs, func(r string) bool { return strings.Contains(r, "make test-integration") }) {
		t.Errorf("out = %q, floor runs = %v; want the landing and the floor run", out, j.runs)
	}
	verdict, readErr := os.ReadFile(filepath.Join(j.work.Dir, ".evolve", "local-ci", after+".json"))
	if readErr != nil || !strings.Contains(string(verdict), `"verdict": "green"`) {
		t.Errorf("the new head has no green verdict record: %q, %v", verdict, readErr)
	}
	if tips := j.work.Git("for-each-ref", "refs/remotes/"); strings.TrimSpace(tips) != "" {
		t.Errorf("the local batch created remote-tracking refs: %s", tips)
	}
}

func TestIntegrationBatchLocalSecondRunLandsNothingAndSettlesNothing(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.pr(t, 1, "docs: a", "a.md", "a\n")
	if rc, _, errb := j.run("record-pr", "--pr", "1", "--class", "docs-review"); rc != 0 {
		t.Fatal(errb)
	}
	if rc, _, errb := j.run("batch"); rc != 0 {
		t.Fatalf("first batch: %s", errb)
	}
	landed := j.mainHead()
	floorRuns := len(j.runs)

	rc, out, errb := j.run("batch")

	if rc != 0 || j.mainHead() != landed || !strings.Contains(out, "batch: 0 PRs\n") || !strings.HasSuffix(out, "landed: \n") {
		t.Errorf("a second batch: rc=%d out=%q err=%q moved main=%v; want rc 0, an empty batch, no landed record and main unmoved", rc, out, errb, j.mainHead() != landed)
	}
	if len(j.runs) != floorRuns {
		t.Errorf("a second batch ran the floor again: %v", j.runs[floorRuns:])
	}
	if len(j.ghCalls) != 0 {
		t.Errorf("gh calls: %v (rc=%d out=%q err=%q)", j.ghCalls, rc, out, errb)
	}
}

func TestRecordVerbsFailWhenTheRootHasNoReviewStore(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(localPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	env := integrationEnv{Git: integration.SysGit(), Root: root, Wave: "l1"}
	for _, args := range [][]string{{"record", "--branch", "cl/unit", "--reviewed"}, {"record-pr", "--pr", "3", "--reviewed"}} {
		var out, errb bytes.Buffer

		rc := runIntegrationEnv(env, args, &out, &errb)

		if rc != exitIO || out.Len() != 0 || errb.Len() == 0 {
			t.Errorf("%v: rc=%d out=%q err=%q; want exit %d and a message on stderr", args, rc, out.String(), errb.String(), exitIO)
		}
	}
}

func TestMainSourceOfRefusesAPolicyFileThatDoesNotParse(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, `{"integration":`)

	source, err := mainSourceOf(j.work.Dir)

	if err == nil || source != "" {
		t.Fatalf("mainSourceOf = %q, %v; want the parse failure and no source", source, err)
	}
	if rc, _, errb := j.run("batch", "--dry-run"); rc != exitIO || errb == "" {
		t.Errorf("batch rc=%d err=%q; want exit %d, because a corrupt policy must not become github", rc, errb, exitIO)
	}
}

func TestEveryMainSourceReaderRefusesACorruptPolicyAndAnUnknownWord(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ body, named string }{
		"a corrupt policy": {`{"integration":`, "policy: parse"},
		"an unknown word":  {`{"integration":{"main_source":"origin"}}`, "integration.main_source must be github or local"},
	} {
		body := c.body
		verbs := map[string][]string{
			"record-pr": {"record-pr", "--pr", "1", "--class", "docs-review"},
			"record":    {"record", "--branch", "cl/unit", "--class", "docs-review"},
			"batch":     {"batch"},
			"dry batch": {"batch", "--dry-run"},
		}
		for verb, args := range verbs {
			t.Run(name+" "+verb, func(t *testing.T) {
				t.Parallel()
				j := newLocalJourney(t, body)

				rc, out, errb := j.run(args...)

				if rc != exitIO || out != "" || !strings.Contains(errb, c.named) || len(j.ghCalls) != 0 {
					t.Fatalf("rc=%d out=%q err=%q gh=%v; want exit %d and the error %q, because the key never falls back to github", rc, out, errb, j.ghCalls, exitIO, c.named)
				}
			})
		}
		t.Run(name+" ratchet record", func(t *testing.T) {
			t.Parallel()
			j := newLocalJourney(t, body)

			path, err := recordRatchetPR(ratchetRecordRequest{root: j.work.Dir, pr: 1, bind: ratchetListsBinder, env: j.env, warn: io.Discard})

			_, want := mainSourceOf(j.work.Dir)
			if err == nil || want == nil || err.Error() != want.Error() || path != "" || len(j.ghCalls) != 0 {
				t.Fatalf("recordRatchetPR = %q, %v, gh=%v; want the error %q and no gh call", path, err, j.ghCalls, c.named)
			}
		})
	}
}

func TestTrainForChoosesThePortsOfTheMainSource(t *testing.T) {
	t.Parallel()
	local, err := newLocalJourney(t, localPolicy).env.trainFor(newLocalJourney(t, localPolicy).work.Dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := local.Sync.(integration.LocalSync); !ok || local.L2.Pack != nil || local.L2.Composer.Stage != "" {
		t.Errorf("local train: Sync %T, L2.Pack nil %v, stage %q; want LocalSync, no per-batch pack and the zero stage", local.Sync, local.L2.Pack == nil, local.L2.Composer.Stage)
	}
	stepped, steppedOK := local.MainCI.(integration.StepMainCI)
	localCI, ok := stepped.MainCI.(integration.LocalCI)
	if !steppedOK || !ok || len(localCI.Pack) == 0 || localCI.Pack[len(localCI.Pack)-1].Name != "acs-durable" {
		t.Errorf("local main CI = %T with pack %v; want a step over a LocalCI whose pack ends with acs-durable", local.MainCI, localCI.Pack)
	}
	if _, ok := local.Main.(integration.StepMain); !ok {
		t.Errorf("local main = %T, want StepMain", local.Main)
	}
	if _, ok := local.Host.(integration.RecordHost); !ok {
		t.Errorf("local train host = %T, want RecordHost", local.Host)
	}
	j := newLocalJourney(t, "")
	github, err := j.env.trainFor(j.work.Dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := github.Sync.(integration.FetchSync); !ok || github.L2.Pack == nil {
		t.Errorf("github train: Sync %T, L2.Pack nil %v; want FetchSync and the pack kept", github.Sync, github.L2.Pack == nil)
	}
	if n := len(github.L2.Pack); n != 6 || slices.ContainsFunc(github.L2.Pack, func(s integration.PackStep) bool { return s.Name == "acs-durable" }) {
		t.Errorf("github layer pack has %d steps %v; want the six steps with no acs-durable", n, github.L2.Pack)
	}
	if _, ok := github.Host.(integration.GhHost); !ok {
		t.Errorf("github train host = %T, want GhHost", github.Host)
	}
	if _, ok := github.Main.(integration.StepMain); ok {
		t.Errorf("github main = %T, want no step", github.Main)
	}
	if _, ok := github.MainCI.(integration.StepMainCI); ok {
		t.Errorf("github main CI = %T, want no step", github.MainCI)
	}
}

func TestIntegrationBatchRefusesAnUnknownMainSource(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, `{"integration":{"main_source":"origin"}}`)

	rc, _, errb := j.run("batch", "--dry-run")

	if rc != exitIO || !strings.Contains(errb, "integration.main_source") {
		t.Fatalf("rc=%d err=%q; want exit %d and the key named", rc, errb, exitIO)
	}
}

func TestIntegrationBatchLocalRefusesARedBaseVerdict(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.pr(t, 1, "docs: a", "a.md", "a\n")
	if rc, _, errb := j.run("record-pr", "--pr", "1", "--class", "docs-review"); rc != 0 {
		t.Fatal(errb)
	}
	j.env.Run = func(context.Context, string, ...string) (string, int, error) { return "FAIL", 1, nil }
	before := j.mainHead()

	rc, _, errb := j.run("batch")

	if rc != exitRefused || !strings.Contains(errb, "is not green") || j.mainHead() != before {
		t.Fatalf("rc=%d err=%q main moved=%v; want a refusal on the red base and no landing", rc, errb, j.mainHead() != before)
	}
}

func TestRedReportCIDelegatesAndHandlesEdgeCases(t *testing.T) {
	t.Parallel()
	tip := strings.Repeat("a", 40)
	ci := integration.LocalCI{
		Dir: t.TempDir(),
		Pack: []integration.PackStep{
			{Name: "pass", Run: func(context.Context, string, string) (integration.TestOutcome, error) {
				return integration.TestOutcome{Green: true}, nil
			}},
			{Name: "fail", Run: func(context.Context, string, string) (integration.TestOutcome, error) {
				return integration.TestOutcome{Green: false, Output: "compile error\n"}, nil
			}},
		},
	}

	var buf bytes.Buffer
	wrapped := redReportCI{ci: ci, warn: &buf}
	if verdict, err := wrapped.Watch(context.Background(), integration.PR{Tip: tip}); err != nil || verdict != integration.Red {
		t.Fatalf("Watch = %q, %v; want red", verdict, err)
	}
	if !strings.Contains(buf.String(), "red tier fail") || !strings.Contains(buf.String(), "compile error") {
		t.Errorf("warn = %q; want fallback failure output", buf.String())
	}

	redReportCI{ci: ci, warn: nil}.reportRed(tip)
	var absentBuf bytes.Buffer
	redReportCI{ci: ci, warn: &absentBuf}.reportRed(strings.Repeat("b", 40))
	if absentBuf.Len() != 0 {
		t.Errorf("absent record wrote %q", absentBuf.String())
	}
	if got := redTierBody("   \n"); got != "" {
		t.Errorf("redTierBody whitespace = %q, want empty", got)
	}

	emptyCI := integration.LocalCI{
		Dir: t.TempDir(),
		Pack: []integration.PackStep{{
			Name: "empty-fail",
			Run: func(context.Context, string, string) (integration.TestOutcome, error) {
				return integration.TestOutcome{Green: false, Output: "   \n"}, nil
			},
		}},
	}
	var emptyBuf bytes.Buffer
	if verdict, err := (redReportCI{ci: emptyCI, warn: &emptyBuf}).Watch(context.Background(), integration.PR{Tip: tip}); err != nil || verdict != integration.Red {
		t.Fatalf("empty Watch = %q, %v; want red", verdict, err)
	}
	if emptyBuf.Len() != 0 {
		t.Errorf("empty red tier output wrote %q", emptyBuf.String())
	}
}
