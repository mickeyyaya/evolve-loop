package main

import (
	"context"
	"fmt"
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
)

func recordCompositionReceipt(ctx context.Context, log io.Writer, worktree string, scope changedpkgs.Scope, results map[string]ciparity.GateOutcome) {
	if scope.Full || results[composedTestGate].Status != "pass" {
		return
	}
	packages, scoped := composedGateScopes[composedTestGate].packages(scope, worktree)
	if !scoped || len(packages) == 0 {
		return
	}
	if err := ship.WriteCompositionReceipt(ctx, worktree, packages); err != nil {
		fmt.Fprintf(log, "[orchestrator] composition receipt not written: %v; ship runs the importer backstop in full\n", err)
	}
}
