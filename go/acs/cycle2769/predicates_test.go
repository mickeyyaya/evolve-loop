//go:build acs

package cycle2769

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	buildTimeout   = 4 * time.Minute
	syncTimeout    = 2 * time.Minute
	journeyTest    = "TestBoundaryStampHeadRecord"
	itemRel        = ".evolve/inbox/a.json"
	itemBefore     = `{"id":"a","title":"t"}`
	itemStamped    = `{"id":"a","title":"t","route":"console-manual"}`
	codeRel        = "base.txt"
	committedStamp = "committed 1 inbox stamp(s) the loop wrote"
)

var scratchDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cycle2769-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	scratchDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type builtBinary struct {
	path string
	err  error
}

var evolveBinary = sync.OnceValue(func() builtBinary {
	out := filepath.Join(scratchDir, "evolve")
	ctx, cancel := context.WithTimeout(context.Background(), buildTimeout)
	defer cancel()
	modDir, err := acsassert.ModuleDir(".")
	if err != nil {
		return builtBinary{err: err}
	}
	run := sysexec.WithEnv(sysexec.DefaultRunner, ipcenv.GoTestEnv())
	stdout, stderr, code, runErr := sysexec.Capture(ctx, run, modDir, "go", "build", "-o", out, "./cmd/evolve")
	if code != 0 || runErr != nil {
		return builtBinary{err: fmt.Errorf("go build exited %d: %v\n%s", code, runErr, acsassert.OutputTail(stdout+stderr, 30))}
	}
	return builtBinary{path: out}
})

func localPack() []integration.PackStep { return integration.LocalPack(nil, nil) }

func verdictDir(plane string) string {
	return filepath.Join(paths.EvolveDirOf(plane), integration.LocalCIDir)
}

func headOf(t *testing.T, hub gittest.LocalHub) string {
	t.Helper()
	return hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
}

func seedStrongRecord(t *testing.T, plane, commit string, verdict integration.Verdict) {
	t.Helper()
	pack := localPack()
	tiers := make([]integration.TierResult, len(pack))
	for i, step := range pack {
		tiers[i] = integration.TierResult{Name: step.Name, Green: true, Seconds: 1}
	}
	rec := integration.VerdictRecord{
		Schema: integration.LocalCISchema, Commit: commit, Profile: integration.LocalCIProfile,
		Verdict: integration.Green, Tiers: tiers, FinishedAt: time.Now().UTC(),
	}
	if verdict == integration.Red {
		tiers[len(tiers)-1].Green = false
		rec.Verdict, rec.Red = integration.Red, []string{tiers[len(tiers)-1].Name}
	}
	writeRecordFile(t, plane, rec)
}

func writeRecordFile(t *testing.T, plane string, rec integration.VerdictRecord) {
	t.Helper()
	body, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	dir := verdictDir(plane)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(dir, rec.Commit), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func recordAt(t *testing.T, plane, commit string) (integration.VerdictRecord, integration.Coverage) {
	t.Helper()
	ci := integration.LocalCI{Dir: verdictDir(plane), Pack: localPack()}
	rec, coverage, err := ci.Read(commit)
	if err != nil {
		t.Fatalf("read the verdict record of %s: %v", commit, err)
	}
	return rec, coverage
}

func recordFiles(t *testing.T, plane string) []string {
	t.Helper()
	entries, err := os.ReadDir(verdictDir(plane))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func seedPendingStamp(t *testing.T, hub gittest.LocalHub) {
	t.Helper()
	item := filepath.Join(hub.Plane, filepath.FromSlash(itemRel))
	if err := os.MkdirAll(filepath.Dir(item), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item, []byte(itemBefore), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Bare.Git("-C", hub.Plane, "add", itemRel)
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "item a")
}

func writePendingStamp(t *testing.T, hub gittest.LocalHub) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(hub.Plane, filepath.FromSlash(itemRel)), []byte(itemStamped), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hubWithGreenParent(t *testing.T) (gittest.LocalHub, string) {
	t.Helper()
	hub := gittest.NewLocalHub(t)
	seedPendingStamp(t, hub)
	parent := headOf(t, hub)
	seedStrongRecord(t, hub.Plane, parent, integration.Green)
	writePendingStamp(t, hub)
	return hub, parent
}

func runSyncMain(t *testing.T, plane string) (int, string, string) {
	t.Helper()
	built := evolveBinary()
	if built.err != nil {
		t.Fatalf("evolve binary: %v", built.err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()
	identity := []string{
		"GIT_AUTHOR_NAME=gittest", "GIT_AUTHOR_EMAIL=gittest@example.com",
		"GIT_COMMITTER_NAME=gittest", "GIT_COMMITTER_EMAIL=gittest@example.com",
		"GIT_TERMINAL_PROMPT=0",
	}
	env := ipcenv.GoTestEnv(append(gittest.ConfigEnv(), identity...)...)
	run := sysexec.WithEnv(sysexec.DefaultRunner, env)
	stdout, stderr, code, err := sysexec.Capture(ctx, run, plane, built.path, "sync-main", "--project-root", plane)
	if err != nil {
		t.Fatalf("run evolve sync-main: %v", err)
	}
	return code, stdout, stderr
}

func requireStampCommitted(t *testing.T, hub gittest.LocalHub, parent string, code int, stdout, stderr string) string {
	t.Helper()
	if code != 0 || !strings.Contains(stdout, committedStamp) {
		t.Fatalf("sync-main exit %d, stdout %q, stderr %q; want 0 and the stamp committed", code, stdout, stderr)
	}
	head := headOf(t, hub)
	if head == parent {
		t.Fatalf("HEAD stayed at %s; the stamp commit must move the local main", parent)
	}
	return head
}

func TestC2769_001_BoundaryStampCommitHeadHasAGreenStrongRecord(t *testing.T) {
	hub, parent := hubWithGreenParent(t)

	code, stdout, stderr := runSyncMain(t, hub.Plane)
	head := requireStampCommitted(t, hub, parent, code, stdout, stderr)

	rec, coverage := recordAt(t, hub.Plane, head)
	if coverage != integration.Covers {
		t.Fatalf("the head %s after the stamp commit has coverage %v; want Covers: the loop would refuse to launch at S3-D22", head, coverage)
	}
	if rec.Verdict != integration.Green || rec.Commit != head {
		t.Errorf("head record = verdict %q commit %q; want green and bound to %s", rec.Verdict, rec.Commit, head)
	}
	peek, err := integration.LocalPeek{CI: integration.LocalCI{Dir: verdictDir(hub.Plane), Pack: localPack()}}.Watch(context.Background(), integration.PR{Tip: head})
	if err != nil || peek != integration.Green {
		t.Errorf("the wave launch reader (LocalPeek) on the head = %q, %v; want green", peek, err)
	}
	if _, parentCoverage := recordAt(t, hub.Plane, parent); parentCoverage != integration.Covers {
		t.Errorf("the parent record lost its coverage (%v): the carry must copy, never move", parentCoverage)
	}
}

func TestC2769_002_NoStampMeansNoNewCommitAndNoNewRecord(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	seedPendingStamp(t, hub)
	parent := headOf(t, hub)
	seedStrongRecord(t, hub.Plane, parent, integration.Green)
	before := recordFiles(t, hub.Plane)

	code, stdout, stderr := runSyncMain(t, hub.Plane)

	if code != 0 {
		t.Fatalf("sync-main exit %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
	if head := headOf(t, hub); head != parent {
		t.Errorf("HEAD moved from %s to %s with no stamp to commit", parent, head)
	}
	if after := recordFiles(t, hub.Plane); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("record files %v after sync-main with no stamp; want unchanged %v", after, before)
	}
}

func TestC2769_003_AJourneyTestRunsTheRealSyncMainAtLocal(t *testing.T) {
	modDir := acsassert.GoModuleDir(t)
	if !acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir: modDir, Package: "./cmd/evolve", Pattern: "^" + journeyTest + "$", Names: []string{journeyTest},
	}) {
		return
	}
	declaring := declaringFiles(t, filepath.Join(modDir, "cmd", "evolve"))
	if len(declaring) == 0 {
		t.Fatalf("no _test.go file under cmd/evolve declares func %s", journeyTest)
	}
	for _, path := range declaring {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "runSyncMain(") || !strings.Contains(string(body), "NewLocalHub(") {
			t.Errorf("%s declares %s but does not call runSyncMain( in a gittest.NewLocalHub temporary hub: a fake verb is no journey", path, journeyTest)
		}
	}
}

func declaringFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "func "+journeyTest+"(") {
			out = append(out, f)
		}
	}
	return out
}

func TestC2769_004_ACodeChangeInsideTheStampCommitNeverInheritsARecord(t *testing.T) {
	hub, parent := hubWithGreenParent(t)
	hooks := t.TempDir()
	hook := "#!/bin/sh\nprintf 'code change\\n' >> " + codeRel + "\ngit add " + codeRel + "\n"
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	hub.Bare.Git("-C", hub.Plane, "config", "core.hooksPath", hooks)

	code, stdout, stderr := runSyncMain(t, hub.Plane)
	head := requireStampCommitted(t, hub, parent, code, stdout, stderr)

	changed := hub.Bare.Git("-C", hub.Plane, "diff", "--name-only", parent, head)
	if !strings.Contains(changed, codeRel) {
		t.Fatalf("setup broken: the stamp commit changed %q, not %s", changed, codeRel)
	}
	if _, coverage := recordAt(t, hub.Plane, head); coverage == integration.Covers {
		t.Errorf("the head %s changes code (%s) yet inherited a verdict record: a code change must be tested, never carried", head, strings.TrimSpace(changed))
	}
}

func TestC2769_005_ACodeCommitBetweenTheRecordAndTheStampNeverInheritsARecord(t *testing.T) {
	hub, recorded := hubWithGreenParent(t)
	if err := os.WriteFile(filepath.Join(hub.Plane, codeRel), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Bare.Git("-C", hub.Plane, "add", codeRel)
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "code change", "--", codeRel)
	codeCommit := headOf(t, hub)

	code, stdout, stderr := runSyncMain(t, hub.Plane)
	head := requireStampCommitted(t, hub, codeCommit, code, stdout, stderr)

	if _, coverage := recordAt(t, hub.Plane, head); coverage == integration.Covers {
		t.Errorf("the head %s sits on the unrecorded code commit %s, which differs from the recorded %s in %s; it inherited a record", head, codeCommit, recorded, codeRel)
	}
	if _, coverage := recordAt(t, hub.Plane, codeCommit); coverage == integration.Covers {
		t.Errorf("the code commit %s gained a record from sync-main; only the verify verb may write one", codeCommit)
	}
}

func TestC2769_006_ARedParentRecordIsNeverCarriedAsGreen(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	seedPendingStamp(t, hub)
	parent := headOf(t, hub)
	seedStrongRecord(t, hub.Plane, parent, integration.Red)
	writePendingStamp(t, hub)

	code, stdout, stderr := runSyncMain(t, hub.Plane)
	head := requireStampCommitted(t, hub, parent, code, stdout, stderr)

	if rec, coverage := recordAt(t, hub.Plane, head); coverage == integration.Covers && rec.Verdict == integration.Green {
		t.Errorf("the head %s holds a green record carried from a red parent %s", head, parent)
	}
}

func TestC2769_007_ALaneOnlyParentRecordIsNeverCarriedAsAStrongVerdict(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	seedPendingStamp(t, hub)
	parent := headOf(t, hub)
	laneTier := []integration.TierResult{{Name: integration.LaneFloorTier, Green: true}}
	if _, err := integration.WriteLaneRecord(verdictDir(hub.Plane), parent, laneTier, time.Now()); err != nil {
		t.Fatal(err)
	}
	writePendingStamp(t, hub)

	code, stdout, stderr := runSyncMain(t, hub.Plane)
	head := requireStampCommitted(t, hub, parent, code, stdout, stderr)

	if _, coverage := recordAt(t, hub.Plane, head); coverage == integration.Covers {
		t.Errorf("the head %s holds a strong record carried from a lane record of %s: a lane record is no verdict of the base", head, parent)
	}
}

func TestC2769_008_AParentWithNoRecordLeavesTheStampHeadWithNoRecord(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	seedPendingStamp(t, hub)
	parent := headOf(t, hub)
	writePendingStamp(t, hub)

	code, stdout, stderr := runSyncMain(t, hub.Plane)
	head := requireStampCommitted(t, hub, parent, code, stdout, stderr)

	if _, coverage := recordAt(t, hub.Plane, head); coverage != integration.Absent {
		t.Errorf("the head %s has coverage %v from a parent with no record; want Absent: nothing to carry", head, coverage)
	}
	if files := recordFiles(t, hub.Plane); len(files) != 0 {
		t.Errorf("sync-main wrote record files %v with no record to carry", files)
	}
}
