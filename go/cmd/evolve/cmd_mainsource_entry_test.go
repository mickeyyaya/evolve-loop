package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
)

func newLocalDeclaredHub(t *testing.T) s3aHub {
	t.Helper()
	return newLocalDeclaredHubWith(t, localPolicy)
}

func newLocalDeclaredHubWith(t *testing.T, policyBody string) s3aHub {
	t.Helper()
	h := newS3aHub(t)
	writeShipPolicy(t, h.plane, policyBody)
	h.bare.Git("config", "--local", "evolve.mainSource", "local")
	return h
}

func (h s3aHub) snapshot() string {
	return h.bare.Git("for-each-ref") + "|" + h.bare.Git("worktree", "list", "--porcelain")
}

func assertNoCycleStateUnder(t *testing.T, h s3aHub) {
	t.Helper()
	for _, name := range []string{"runs", "workspaces", "state.json"} {
		if _, err := os.Stat(filepath.Join(h.unit, ".evolve", name)); err == nil {
			t.Errorf(".evolve/%s exists after a refused entry; a phase or a cycle record began", name)
		}
	}
}

func TestEvolveCycleRunAtLocalWithTheStageEnforceRefusesAtTheEntryBeforeAnyPhase(t *testing.T) {
	noopCycleRunReapers(t)
	h := newLocalDeclaredHubWith(t, localEnforcePolicy)
	before := h.snapshot()
	var stdout, stderr bytes.Buffer

	rc := runCycleRun([]string{"--project-root", h.unit, "--goal-hash", "abcd1234"}, &stdout, &stderr)

	if rc != exitRoutingRefused {
		t.Fatalf("runCycleRun rc = %d, stderr = %q; want %d", rc, stderr.String(), exitRoutingRefused)
	}
	if want := "evolve cycle run: " + integration.ErrEnforceAtLocal.Error(); !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q; want the refusal %q", stderr.String(), want)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q; a refused run writes no cycle result", stdout.String())
	}
	if after := h.snapshot(); after != before {
		t.Errorf("the refused run moved a ref or made a lane worktree:\nbefore %s\nafter  %s", before, after)
	}
	assertNoCycleStateUnder(t, h)
}

func TestEvolveLoopAtLocalWithTheStageEnforceRefusesAtTheEntryBeforeAnyPhase(t *testing.T) {
	noopCycleRunReapers(t)
	h := newLocalDeclaredHubWith(t, localEnforcePolicy)
	before := h.snapshot()
	evolveDir := filepath.Join(h.unit, ".evolve")
	prevPreflight := runLoopPreflightFn
	t.Cleanup(func() { runLoopPreflightFn = prevPreflight })
	preflights := 0
	runLoopPreflightFn = func(loopConfig, io.Writer) looppreflight.Result {
		preflights++
		return forcedHalt()
	}
	cfg, rc := parseLoopArgs(haltedLoopArgs(h.unit, evolveDir), io.Discard)
	if rc != 0 {
		t.Fatalf("parseLoopArgs rc = %d", rc)
	}
	cfg.announce = silentLoop
	var stderr bytes.Buffer

	exit := runLoopBatch(cfg, nil, io.Discard, &stderr)

	if exit != exitRoutingRefused {
		t.Fatalf("runLoopBatch exit = %d, stderr = %q; want %d", exit, stderr.String(), exitRoutingRefused)
	}
	if want := "evolve loop: " + integration.ErrEnforceAtLocal.Error(); !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q; want the refusal %q", stderr.String(), want)
	}
	if preflights != 0 {
		t.Errorf("the preflight ran %d times after the refusal; no phase may start", preflights)
	}
	if after := h.snapshot(); after != before {
		t.Errorf("the refused loop moved a ref or made a lane worktree:\nbefore %s\nafter  %s", before, after)
	}
	assertNoCycleStateUnder(t, h)
}

func TestWireOrchestratorDepsCarriesTheResolvedMainIntoTheResultAndTheOrchestrator(t *testing.T) {
	h := newLocalDeclaredHub(t)

	d := wireOrchestratorDeps(h.unit, filepath.Join(h.unit, ".evolve"), io.Discard, routingRun{})
	defer d.closeSignals()

	if d.Main.Source != "local" || d.Main.Ref != "refs/heads/main" {
		t.Fatalf("Main = %+v; want the local main the hub declares, so that the entry refusal can fire", d.Main)
	}
	if d.refusal() != nil {
		t.Errorf("refusal = %v; want none at the stage shadow", d.refusal())
	}
	if d.Orchestrator == nil {
		t.Fatal("no orchestrator was wired")
	}
	if got, ok := d.Orchestrator.MainSourceProbe(); !ok || got != d.Main {
		t.Errorf("orchestrator main = %+v, %v; want the same Main as the result (invariant I8: one cycle sees one source)", got, ok)
	}
}

func TestShipRunnerOfTheWiringHoldsTheSourceTheCycleStartedWith(t *testing.T) {
	h := newS3aHub(t)
	d := wireOrchestratorDeps(h.unit, filepath.Join(h.unit, ".evolve"), io.Discard, routingRun{})
	defer d.closeSignals()
	if d.Main.Source != "github" {
		t.Fatalf("Main = %+v; want github before the flip", d.Main)
	}
	writeShipPolicy(t, h.plane, localPolicy)
	h.bare.Git("config", "--local", "evolve.mainSource", "local")

	_, err := d.Runners[core.PhaseShip].Run(context.Background(), core.PhaseRequest{ProjectRoot: h.unit, Cycle: 1})

	if !errors.Is(err, ship.ErrMainSourceChanged) {
		t.Fatalf("ship runner err = %v; want ErrMainSourceChanged, which needs Config.MainSource from the wired Main", err)
	}
}
