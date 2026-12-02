package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type remoteRecorder struct {
	forbidden []string
}

func (r *remoteRecorder) install(t *testing.T) {
	t.Helper()
	prev := ratchetRun
	t.Cleanup(func() { ratchetRun = prev })
	ratchetRun = r.run
}

func (r *remoteRecorder) run(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	remote := name == "gh"
	if name == "git" && len(args) > 0 {
		switch args[0] {
		case "fetch", "push", "pull", "ls-remote", "remote":
			remote = true
		}
	}
	if remote {
		r.forbidden = append(r.forbidden, name+" "+strings.Join(args, " "))
		fmt.Fprintln(stderr, "a remote command ran at local")
		return 1, nil
	}
	return sysexec.DefaultRunner(ctx, name, dir, args, env, stdin, stdout, stderr)
}

const (
	looseOffenders = `{"internal/fixture.Big": 90, "internal/fixture.Gone": 60}`
	rawBaseline    = `{"internal/fixture/raw_test.go": 1}`
)

func newLocalRatchetPlane(t *testing.T, stage string) localPlane {
	t.Helper()
	return newLocalRatchetPlaneWith(t, stage, looseOffenders, rawBaseline)
}

func newLocalRatchetPlaneWith(t *testing.T, stage, offenders, rawgit string) localPlane {
	t.Helper()
	r := gittest.Fixture(t)
	r.Write(".gitignore", ".evolve/\n")
	r.Write("go/internal/fixture/raw_test.go", "package fixture\n\nimport \"testing\"\n\nfunc TestRaw(t *testing.T) {\n\t_ = []string{"+strconv.Quote("gi"+"t")+", "+strconv.Quote("in"+"it")+"}\n}\n")
	r.Write(rawGitBaselinePath, rawgit)
	var src strings.Builder
	src.WriteString("package fixture\n\nfunc Big() int {\n\ttotal := 0\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&src, "\ttotal += %d\n", i)
	}
	src.WriteString("\treturn total\n}\n")
	r.Write("go/internal/fixture/big.go", src.String())
	r.Write(ratchetListPath, offenders)
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", "seed")
	r.Write(".evolve/policy.json", `{"integration":{"main_source":"local"},"boundary":{"ratchet_merge":{"stage":"`+stage+`"}}}`)
	if err := mainsource.SetHubDeclaration(context.Background(), mainsource.SysGit(), r.Dir, "local"); err != nil {
		t.Fatal(err)
	}
	return localPlane{Repo: r, base: strings.TrimSpace(r.Git("rev-parse", "refs/heads/main"))}
}

func (p localPlane) tighten(t *testing.T) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rc := runBoundaryRatchetTighten([]string{"--project-root", p.Dir}, nil, &stdout, &stderr)
	return rc, stdout.String(), stderr.String()
}

func (p localPlane) ratchetBranches() []string {
	out := strings.TrimSpace(p.Git("for-each-ref", "--format=%(refname:short)", "refs/heads/chore/"))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func TestRatchetAndCheckpointAtLocalWriteNothingToGitHub(t *testing.T) {
	rec := &remoteRecorder{}
	rec.install(t)
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlane(t, "enforce")

	rc, out, errOut := p.tighten(t)

	if rc != 0 || strings.Contains(errOut, "WARN") {
		t.Fatalf("rc=%d stdout=%q stderr=%q, want a clean step", rc, out, errOut)
	}
	if len(rec.forbidden) != 0 {
		t.Fatalf("remote commands ran at local: %q", rec.forbidden)
	}
	branches := p.ratchetBranches()
	wantName := ratchetBranchPrefix + time.Now().UTC().Format("2006-01-02")
	if len(branches) != 1 || branches[0] != wantName {
		t.Fatalf("branches = %v, want the dated branch %s", branches, wantName)
	}
	branch := branches[0]
	if got := p.Git("show", branch+":"+ratchetListPath); got != "{\n  \"internal/fixture.Big\": 64\n}" {
		t.Errorf("%s holds %q, want the tightened list", branch, got)
	}
	if parent := strings.TrimSpace(p.Git("rev-parse", branch+"^")); parent != p.base {
		t.Errorf("%s^ = %s, want main %s", branch, parent, p.base)
	}
	if got := strings.TrimSpace(p.Git("rev-parse", "refs/heads/main")); got != p.base {
		t.Errorf("main moved to %s; the step never moves main", got)
	}
	if status := p.Git("status", "--porcelain"); status != "" {
		t.Errorf("the plane tree is dirty: %q", status)
	}
	if list := p.Git("worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Errorf("the step left a worktree behind:\n%s", list)
	}
	record, ok := integration.FindConsoleRecord(p.Dir, integration.BranchRef(branch))
	if !ok || record.Audit.Class != integration.RatchetListsClass {
		t.Fatalf("record = %+v, %v; want a branch record of class %s", record, ok, integration.RatchetListsClass)
	}
}

func TestRatchetAtLocalShadowRecordsNothingAndNamesTheBranch(t *testing.T) {
	rec := &remoteRecorder{}
	rec.install(t)
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlane(t, "shadow")

	rc, out, errOut := p.tighten(t)

	branches := p.ratchetBranches()
	if rc != 0 || errOut != "" || len(branches) != 1 {
		t.Fatalf("rc=%d stderr=%q branches=%v", rc, errOut, branches)
	}
	if !strings.Contains(out, "would record branch "+branches[0]) {
		t.Errorf("stdout %q, want the would-record line for %s", out, branches[0])
	}
	if _, ok := integration.FindConsoleRecord(p.Dir, integration.BranchRef(branches[0])); ok {
		t.Error("the shadow stage wrote a record")
	}
}

func TestRatchetAtLocalKeepsAnUnchangedBranchAndALandedListLandsNothing(t *testing.T) {
	rec := &remoteRecorder{}
	rec.install(t)
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlane(t, "enforce")
	p.tighten(t)
	branches := p.ratchetBranches()
	if len(branches) != 1 {
		t.Fatalf("the first run left branches %v, want one", branches)
	}
	branch := branches[0]
	tip := strings.TrimSpace(p.Git("rev-parse", branch))

	rc, out, errOut := p.tighten(t)

	if rc != 0 || errOut != "" || !strings.Contains(out, "unchanged, kept branch "+branch) {
		t.Fatalf("rerun rc=%d stdout=%q stderr=%q", rc, out, errOut)
	}
	if got := strings.TrimSpace(p.Git("rev-parse", branch)); got != tip {
		t.Errorf("the branch moved from %s to %s", tip, got)
	}
}

func TestRatchetAtLocalRerunReportsAgainAndLeavesTheRecord(t *testing.T) {
	rec := &remoteRecorder{}
	rec.install(t)
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlane(t, "enforce")
	p.tighten(t)
	file := p.recordFile(t, p.ratchetBranches()[0])
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}

	p.tighten(t)

	var got []string
	for _, e := range readProjectSignals(t, filepath.Join(p.Dir, ".evolve")) {
		if e.Code == signalcenter.CodeCLIRatchetMergeDecision {
			got = append(got, e.Fields["decision"])
		}
	}
	if len(got) != 2 || got[0] != decisionDone || got[1] != decisionAgain {
		t.Errorf("decisions = %v, want [%s %s]", got, decisionDone, decisionAgain)
	}
	if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(past) {
		t.Errorf("the record was rewritten on the rerun: %v, %v", info, err)
	}
}

func (p localPlane) decisionFields(t *testing.T) []map[string]string {
	t.Helper()
	var got []map[string]string
	for _, e := range readProjectSignals(t, filepath.Join(p.Dir, ".evolve")) {
		if e.Code == signalcenter.CodeCLIRatchetMergeDecision {
			got = append(got, e.Fields)
		}
	}
	return got
}

func TestRatchetAtLocalOnATightListCreatesNoBranchAndDecidesNone(t *testing.T) {
	rec := &remoteRecorder{}
	rec.install(t)
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlaneWith(t, "enforce", `{"internal/fixture.Big": 64}`, rawBaseline)

	rc, out, errOut := p.tighten(t)

	if rc != 0 || errOut != "" || !strings.Contains(out, "ratchet tighten: tight") {
		t.Fatalf("rc=%d stdout=%q stderr=%q, want the tight line and a clean step", rc, out, errOut)
	}
	if branches := p.ratchetBranches(); len(branches) != 0 {
		t.Errorf("a tight list created branches %v", branches)
	}
	got := p.decisionFields(t)
	if len(got) != 1 || got[0]["decision"] != decisionNone || got[0]["reason"] != "" {
		t.Errorf("decisions = %v, want one %s with no reason", got, decisionNone)
	}
	if records := integration.ListRecords(p.Dir).Listed; len(records) != 0 {
		t.Errorf("a tight list wrote records %v", records)
	}
}

func TestRatchetAtLocalStageOffTightensButEmitsAndRecordsNothing(t *testing.T) {
	rec := &remoteRecorder{}
	rec.install(t)
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlane(t, "off")

	rc, _, errOut := p.tighten(t)

	if rc != 0 || errOut != "" || len(p.ratchetBranches()) != 1 {
		t.Fatalf("rc=%d stderr=%q branches=%v, want the branch committed", rc, errOut, p.ratchetBranches())
	}
	if got := p.decisionFields(t); len(got) != 0 {
		t.Errorf("stage off emitted decisions %v", got)
	}
	if records := integration.ListRecords(p.Dir).Listed; len(records) != 0 {
		t.Errorf("stage off wrote records %v", records)
	}
}

func TestRatchetAtLocalARedScanLeavesNoBranchRecordsNothingAndNamesTheScan(t *testing.T) {
	cases := map[string]struct{ offenders, rawgit, reason string }{
		"size":   {`{"internal/fixture.Big": 60, "internal/fixture.Gone": 60}`, rawBaseline, "scan_size_red"},
		"rawgit": {`{"internal/fixture.Big": 90}`, `{}`, "scan_rawgit_red"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rec := &remoteRecorder{}
			rec.install(t)
			t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
			p := newLocalRatchetPlaneWith(t, "enforce", tc.offenders, tc.rawgit)

			rc, _, errOut := p.tighten(t)

			got := p.decisionFields(t)
			if rc != 0 || !strings.Contains(errOut, "WARN") || len(got) != 1 {
				t.Fatalf("rc=%d stderr=%q decisions=%v", rc, errOut, got)
			}
			if got[0]["decision"] != decisionNo || got[0]["reason"] != tc.reason || got[0]["scans"] != tc.reason {
				t.Errorf("fields=%v, want %s refused as %s", got[0], decisionNo, tc.reason)
			}
			if branches := p.ratchetBranches(); len(branches) != 0 {
				t.Errorf("a red scan left branches %v", branches)
			}
			if records := integration.ListRecords(p.Dir).Listed; len(records) != 0 {
				t.Errorf("a red scan wrote records %v", records)
			}
		})
	}
}

func TestCheckpointPushAtLocalRefusesAndSavesNothing(t *testing.T) {
	tickingCheckpointClock(t)
	h := newCheckpointHub(t)
	runtime := filepath.Join(h.root, "runtime")
	h.store.Git("worktree", "add", "-q", runtime, "main")
	if err := os.MkdirAll(filepath.Join(runtime, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtime, ".evolve", "policy.json"), []byte(localPlanePolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mainsource.SetHubDeclaration(context.Background(), mainsource.SysGit(), h.store.Dir, "local"); err != nil {
		t.Fatal(err)
	}
	dirty := h.worktree("dev/dirty", "feat/dirty")
	writeCheckpointFile(t, dirty, "a.txt", "work\n")

	code, out, errOut := runCheckpointCLI("save", "--push", "--project-root", dirty)

	if code == 0 || !strings.Contains(errOut, "main source is local") {
		t.Errorf("exit %d stderr %q, want a refusal that names the local source", code, errOut)
	}
	if out != "" || h.refs() != "" {
		t.Errorf("stdout %q refs %q; a refused push saves nothing", out, h.refs())
	}
	if code, _, _ := runCheckpointCLI("save", "--project-root", dirty); code != 0 {
		t.Errorf("a save with no push exit %d, want 0 at local", code)
	}
}
