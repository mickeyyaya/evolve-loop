package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
)

func receiptFile(dir string) string {
	return filepath.Join(dir, ".evolve", "composition-receipt.json")
}

func TestComposedGatesTo_AGreenScopedTestGateLeavesAReceiptOfItsPackages(t *testing.T) {
	t.Parallel()
	repo, _ := shadowRebasedLane(t, shadowGreenGates)

	composedGatesTo(&bytes.Buffer{})(context.Background(), repo.Dir)

	body, err := os.ReadFile(receiptFile(repo.Dir))
	if err != nil {
		t.Fatalf("a green scoped test gate leaves a receipt: %v", err)
	}
	var r struct {
		TreeID   string   `json:"tree_id"`
		Packages []string `json:"packages"`
	}
	if err := json.Unmarshal(body, &r); err != nil || r.TreeID == "" || len(r.Packages) == 0 {
		t.Fatalf("receipt = %q (%v), want a tree id and the scoped packages", body, err)
	}
}

func TestComposedGatesTo_ARedTestGateLeavesNoReceipt(t *testing.T) {
	t.Parallel()
	repo, _ := shadowRebasedLane(t, shadowRedTestGate)

	composedGatesTo(&bytes.Buffer{})(context.Background(), repo.Dir)

	if _, err := os.Stat(receiptFile(repo.Dir)); !os.IsNotExist(err) {
		t.Fatalf("a red test gate proves nothing, yet a receipt exists (stat err %v)", err)
	}
}

func TestRecordCompositionReceipt_WritesOnlyAPassedScopedTestGate(t *testing.T) {
	t.Parallel()
	pass := map[string]ciparity.GateOutcome{"test": {Status: "pass"}}
	for name, tc := range map[string]struct {
		scope   changedpkgs.Scope
		results map[string]ciparity.GateOutcome
	}{
		"a full scope":      {changedpkgs.Scope{Full: true, Packages: []string{"./a/..."}}, pass},
		"a failed gate":     {changedpkgs.Scope{Packages: []string{"./a/..."}}, map[string]ciparity.GateOutcome{"test": {Status: "fail"}}},
		"no test gate":      {changedpkgs.Scope{Packages: []string{"./a/..."}}, map[string]ciparity.GateOutcome{}},
		"no scoped package": {changedpkgs.Scope{}, pass},
	} {
		repo, _ := shadowRebasedLane(t, shadowGreenGates)
		recordCompositionReceipt(context.Background(), &bytes.Buffer{}, repo.Dir, tc.scope, tc.results)
		if _, err := os.Stat(receiptFile(repo.Dir)); !os.IsNotExist(err) {
			t.Errorf("%s: a receipt was written (stat err %v)", name, err)
		}
	}
}

func TestRecordCompositionReceipt_RecordsThePackagesTheTestGateSpecNames(t *testing.T) {
	original := composedGateScopes[composedTestGate]
	composedGateScopes[composedTestGate] = composedGateScope{
		variable: original.variable,
		packages: func(changedpkgs.Scope, string) ([]string, bool) { return []string{"./only/..."}, true },
	}
	t.Cleanup(func() { composedGateScopes[composedTestGate] = original })
	repo, _ := shadowRebasedLane(t, shadowGreenGates)
	scope := changedpkgs.Scope{Packages: []string{"./a/...", "./b/..."}}

	recordCompositionReceipt(context.Background(), &bytes.Buffer{}, repo.Dir, scope, map[string]ciparity.GateOutcome{composedTestGate: {Status: "pass"}})

	body, err := os.ReadFile(receiptFile(repo.Dir))
	if err != nil {
		t.Fatalf("receipt: %v", err)
	}
	var r struct {
		Packages []string `json:"packages"`
	}
	if err := json.Unmarshal(body, &r); err != nil || len(r.Packages) != 1 || r.Packages[0] != "./only/..." {
		t.Fatalf("receipt packages = %q (%v), want only what the test gate spec ran", body, err)
	}
}

func TestRecordCompositionReceipt_ASpecWithNoScopedPackagesWritesNoReceipt(t *testing.T) {
	original := composedGateScopes[composedTestGate]
	composedGateScopes[composedTestGate] = composedGateScope{
		variable: original.variable,
		packages: func(changedpkgs.Scope, string) ([]string, bool) { return nil, false },
	}
	t.Cleanup(func() { composedGateScopes[composedTestGate] = original })
	repo, _ := shadowRebasedLane(t, shadowGreenGates)

	recordCompositionReceipt(context.Background(), &bytes.Buffer{}, repo.Dir, changedpkgs.Scope{Packages: []string{"./a/..."}}, map[string]ciparity.GateOutcome{composedTestGate: {Status: "pass"}})

	if _, err := os.Stat(receiptFile(repo.Dir)); !os.IsNotExist(err) {
		t.Fatalf("a gate with no scoped packages ran nothing, yet a receipt exists (stat err %v)", err)
	}
}

func TestRecordCompositionReceipt_ALogsAWriteFailureAndKeepsTheGates(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer

	recordCompositionReceipt(context.Background(), &log, t.TempDir(), changedpkgs.Scope{Packages: []string{"./a/..."}}, map[string]ciparity.GateOutcome{"test": {Status: "pass"}})

	if !strings.Contains(log.String(), "composition receipt not written") {
		t.Fatalf("log = %q, want the failed write said", log.String())
	}
}
