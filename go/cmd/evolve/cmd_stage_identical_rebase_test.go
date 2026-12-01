package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

func identicalRebaseRoot(t *testing.T) string {
	t.Helper()
	root := stageProjectRoot(t, `{"gates":{"identical_rebase":{"stage":"shadow"}}}`)
	dir := filepath.Join(root, "go", "internal", "treeidentity")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stub.go"), []byte("package treeidentity\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func identicalRebaseChainFile(t *testing.T, version string, cleanDecisions int) string {
	t.Helper()
	chain := stageevidence.Chain{}
	for i := 1; i <= cleanDecisions; i++ {
		rec := stageevidence.Link("", stageevidence.Record{
			Key: treeidentity.StageKey, Version: version, Kind: stageevidence.KindDecision, ID: i, Seq: 1,
			Fields: map[string]string{"would_skip": "true", "tree_proof": "identical", "scan_scope": "covered", "outcome": "green", "resolution": "none"},
		})
		chain.Records = append(chain.Records, rec)
		chain.Outcomes = append(chain.Outcomes, stageevidence.Outcome{ID: i, Shipped: true})
	}
	return writeStageChain(t, chain)
}

func TestStageVerify_TheIdenticalRebaseKeyNeedsSeventyDecisions(t *testing.T) {
	t.Parallel()
	root := identicalRebaseRoot(t)
	out, _, _ := runStageVerb(t, "verify", treeidentity.StageKey, "--json", "--project-root", root, "--chain", writeStageChain(t, stageevidence.Chain{}))
	version := decodeResult(t, out).Version
	if version == "" {
		t.Fatalf("verify printed no decision version: %q", out)
	}

	short, _, shortCode := runStageVerb(t, "verify", treeidentity.StageKey, "--project-root", root, "--chain", identicalRebaseChainFile(t, version, 69))
	full, _, fullCode := runStageVerb(t, "verify", treeidentity.StageKey, "--project-root", root, "--chain", identicalRebaseChainFile(t, version, 70))

	if shortCode != cliExitFailed || !strings.HasPrefix(short, treeidentity.StageKey+": not ready\n") || !strings.Contains(short, "decisions: 69\n") {
		t.Errorf("69 clean decisions: exit %d, output %q, want not ready", shortCode, short)
	}
	if fullCode != cliExitOK || !strings.HasPrefix(full, treeidentity.StageKey+": ready\n") || !strings.Contains(full, "scorer: identical-rebase\n") {
		t.Errorf("70 clean decisions: exit %d, output %q, want ready by the scorer of the key", fullCode, full)
	}
}
