package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

func TestWithdrawVerbHelpUnknownFlagAndMissingProjectRoot(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if rc := runIntegrationEnv(integrationEnv{Root: t.TempDir()}, []string{"withdraw", "--help"}, &stdout, &stderr); rc != 0 || !strings.Contains(stdout.String(), integrationWithdrawUsage) || stderr.Len() != 0 {
		t.Errorf("help: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runIntegrationEnv(integrationEnv{Root: t.TempDir()}, []string{"withdraw", "--bogus"}, &stdout, &stderr); rc != exitUsage || !strings.Contains(stderr.String(), integrationWithdrawUsage) {
		t.Errorf("unknown flag: rc=%d stderr=%q", rc, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	absent := filepath.Join(t.TempDir(), "does-not-exist")
	if rc := runIntegrationEnv(integrationEnv{Root: t.TempDir()}, []string{"withdraw", "--branch", "cl/x", "--reason", "why", "--project-root", absent}, &stdout, &stderr); rc != exitIO {
		t.Errorf("absent root: rc=%d stderr=%q, want %d", rc, stderr.String(), exitIO)
	}

	stdout.Reset()
	stderr.Reset()
	if rc := runIntegrationEnv(integrationEnv{}, nil, &stdout, &stderr); rc != exitUsage || !strings.Contains(stderr.String(), "withdraw") || !strings.Contains(integrationUsage, "evolve integration withdraw") {
		t.Errorf("sub-verb list: rc=%d stderr=%q", rc, stderr.String())
	}
}

func TestWithdrawVerbUsesProjectRootFlagWithoutLanding(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.recorded(t, "cl/flag-target", "f.md", "f\n")

	var stdout, stderr bytes.Buffer
	env := integrationEnv{Root: t.TempDir()}
	rc := runIntegrationEnv(env, []string{
		"withdraw",
		"--branch", "cl/flag-target",
		"--reason", "landed elsewhere",
		"--project-root", j.work.Dir,
	}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("withdraw with --project-root: rc=%d stderr=%q", rc, stderr.String())
	}
	if _, ok := integration.FindConsoleRecord(j.work.Dir, integration.BranchRef("cl/flag-target")); ok {
		t.Error("live record still present under --project-root")
	}
	raw, err := os.ReadFile(j.supersededPath("cl/flag-target"))
	if err != nil {
		t.Fatalf("read superseded file: %v", err)
	}
	var kept supersededFile
	if err := json.Unmarshal(raw, &kept); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if kept.Reason != "landed elsewhere" || kept.Landing != "" || kept.Record.Branch != "cl/flag-target" {
		t.Errorf("superseded = %+v", kept)
	}
}
