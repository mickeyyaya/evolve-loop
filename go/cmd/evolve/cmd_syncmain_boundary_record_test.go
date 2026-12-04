package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
)

func seedBoundaryRecord(t *testing.T, plane, commit string, verdict integration.Verdict) {
	t.Helper()
	pack := integration.LocalPack(nil, nil)
	tiers := make([]integration.TierResult, len(pack))
	for i, step := range pack {
		tiers[i] = integration.TierResult{Name: step.Name, Green: true, Seconds: 1}
	}
	rec := integration.VerdictRecord{
		Schema:     integration.LocalCISchema,
		Commit:     commit,
		Profile:    integration.LocalCIProfile,
		Verdict:    verdict,
		Tiers:      tiers,
		FinishedAt: time.Now().UTC(),
	}
	if verdict == integration.Red {
		tiers[len(tiers)-1].Green = false
		rec.Red = []string{tiers[len(tiers)-1].Name}
	}
	body, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(paths.EvolveDirOf(plane), integration.LocalCIDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(dir, commit), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func seedBoundaryStampItem(t *testing.T, hub gittest.LocalHub) string {
	t.Helper()
	item := filepath.Join(hub.Plane, ".evolve", "inbox", "a.json")
	if err := os.MkdirAll(filepath.Dir(item), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item, []byte(`{"id":"a","title":"t"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Bare.Git("-C", hub.Plane, "add", ".evolve/inbox/a.json")
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "item a")
	return hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
}

func TestBoundaryStampHeadRecord(t *testing.T) {
	t.Parallel()
	hub := gittest.NewLocalHub(t)
	parent := seedBoundaryStampItem(t, hub)
	seedBoundaryRecord(t, hub.Plane, parent, integration.Green)
	if err := os.WriteFile(filepath.Join(hub.Plane, ".evolve", "inbox", "a.json"), []byte(`{"id":"a","title":"t","route":"console-manual"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("runSyncMain rc=%d stdout=%q stderr=%q; want 0", rc, stdout.String(), stderr.String())
	}

	head := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
	if head == parent {
		t.Fatalf("HEAD stayed at %s; want a new stamp commit", parent)
	}

	ci := integration.LocalCI{
		Dir:  filepath.Join(paths.EvolveDirOf(hub.Plane), integration.LocalCIDir),
		Pack: integration.LocalPack(nil, nil),
	}
	rec, coverage, err := ci.Read(head)
	if err != nil || coverage != integration.Covers || rec.Verdict != integration.Green || rec.Commit != head || rec.Profile != integration.BoundaryProfile {
		t.Fatalf("ci.Read(%s) = rec:%+v coverage:%v err:%v; want green Covers boundary record", head, rec, coverage, err)
	}

	peek, err := integration.LocalPeek{CI: ci}.Watch(context.Background(), integration.PR{Tip: head})
	if err != nil || peek != integration.Green {
		t.Fatalf("LocalPeek.Watch(%s) = %q, %v; want green", head, peek, err)
	}

	status := statusLocalMainCI(context.Background(), productionIntegrationEnv(hub.Plane, time.Now()), hub.Plane)
	if !ciStateOf(status).GreenLocalRecord() {
		t.Fatalf("statusLocalMainCI = %+v; want GreenLocalRecord so wave next launches", status)
	}

	if _, parentCov, err := ci.Read(parent); err != nil || parentCov != integration.Covers {
		t.Fatalf("parent %s coverage = %v, %v; want Covers preserved", parent, parentCov, err)
	}
}

func TestBoundaryStampHeadRecord_RefusesCarryWhenNonInboxOrInvalidParent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(t *testing.T, hub gittest.LocalHub, parent string)
	}{
		{
			name: "code change inside stamp commit via hook",
			setup: func(t *testing.T, hub gittest.LocalHub, parent string) {
				seedBoundaryRecord(t, hub.Plane, parent, integration.Green)
				hooks := t.TempDir()
				hook := "#!/bin/sh\nprintf 'code\\n' >> base.txt\ngit add base.txt\n"
				if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte(hook), 0o755); err != nil {
					t.Fatal(err)
				}
				hub.Bare.Git("-C", hub.Plane, "config", "core.hooksPath", hooks)
			},
		},
		{
			name: "code commit between record and stamp",
			setup: func(t *testing.T, hub gittest.LocalHub, parent string) {
				seedBoundaryRecord(t, hub.Plane, parent, integration.Green)
				if err := os.WriteFile(filepath.Join(hub.Plane, "base.txt"), []byte("code\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				hub.Bare.Git("-C", hub.Plane, "add", "base.txt")
				hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "code commit")
			},
		},
		{
			name: "red parent record",
			setup: func(t *testing.T, hub gittest.LocalHub, parent string) {
				seedBoundaryRecord(t, hub.Plane, parent, integration.Red)
			},
		},
		{
			name: "lane-only parent record",
			setup: func(t *testing.T, hub gittest.LocalHub, parent string) {
				dir := filepath.Join(paths.EvolveDirOf(hub.Plane), integration.LocalCIDir)
				if _, err := integration.WriteLaneRecord(dir, parent, []integration.TierResult{{Name: integration.LaneFloorTier, Green: true}}, time.Now()); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "absent parent record",
			setup: func(t *testing.T, hub gittest.LocalHub, _ string) {
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			hub := gittest.NewLocalHub(t)
			parent := seedBoundaryStampItem(t, hub)
			tc.setup(t, hub, parent)
			beforeSync := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
			if err := os.WriteFile(filepath.Join(hub.Plane, ".evolve", "inbox", "a.json"), []byte(`{"id":"a","title":"t","route":"console-manual"}`), 0o644); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)
			if rc != 0 || !strings.Contains(stdout.String(), "committed 1 inbox stamp(s)") {
				t.Fatalf("runSyncMain rc=%d stdout=%q stderr=%q; want 0 with stamp committed", rc, stdout.String(), stderr.String())
			}

			head := hub.Bare.Git("-C", hub.Plane, "rev-parse", "HEAD")
			if head == beforeSync {
				t.Fatalf("HEAD stayed at %s; want new stamp commit", beforeSync)
			}
			ci := integration.LocalCI{
				Dir:  filepath.Join(paths.EvolveDirOf(hub.Plane), integration.LocalCIDir),
				Pack: integration.LocalPack(nil, nil),
			}
			rec, cov, err := ci.Read(head)
			if err != nil {
				t.Fatalf("ci.Read(%s) err = %v", head, err)
			}
			if cov == integration.Covers && rec.Verdict == integration.Green {
				t.Fatalf("head %s unexpectedly inherited a green strong record: %+v", head, rec)
			}
		})
	}
}

func TestBoundaryStampHeadRecord_ReportsCarryAndGitFailures(t *testing.T) {
	t.Parallel()
	hub := gittest.NewLocalHub(t)
	parent := seedBoundaryStampItem(t, hub)
	dir := filepath.Join(paths.EvolveDirOf(hub.Plane), integration.LocalCIDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(dir, parent), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hub.Plane, ".evolve", "inbox", "a.json"), []byte(`{"id":"a","title":"t","route":"console-manual"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rc := runSyncMain([]string{"--project-root", hub.Plane}, nil, &stdout, &stderr)
	if rc != 1 || !strings.Contains(stderr.String(), "carrying the verdict record") {
		t.Fatalf("runSyncMain with corrupt parent record rc=%d stderr=%q; want rc=1 naming carry failure", rc, stderr.String())
	}

	var out, errb bytes.Buffer
	if got := carryLocalBoundaryRecord(t.TempDir(), nil, "", errors.New("unborn"), &out, &errb); got != 0 {
		t.Errorf("beforeErr != nil: got %d, want 0", got)
	}
	failHead := func(args ...string) (string, error) { return "boom", errors.New("rev-parse") }
	if got := carryLocalBoundaryRecord(t.TempDir(), failHead, strings.Repeat("a", 40), nil, &out, &errb); got != 1 || !strings.Contains(errb.String(), "reading the head") {
		t.Errorf("rev-parse fail: got %d stderr=%q, want 1", got, errb.String())
	}
	errb.Reset()
	failDiff := func(args ...string) (string, error) {
		if args[0] == "rev-parse" {
			return strings.Repeat("b", 40) + "\n", nil
		}
		return "diff boom", errors.New("diff")
	}
	if got := carryLocalBoundaryRecord(t.TempDir(), failDiff, strings.Repeat("a", 40), nil, &out, &errb); got != 1 || !strings.Contains(errb.String(), "reading the tree diff") {
		t.Errorf("diff fail: got %d stderr=%q, want 1", got, errb.String())
	}
}
