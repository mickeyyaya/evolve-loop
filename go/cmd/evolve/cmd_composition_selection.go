package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/testselect"
	"github.com/mickeyyaya/evolve-loop/go/internal/testselect/inputs"
)

const selectionGate = "test"

type selectionRun struct {
	ctx      context.Context
	worktree string
	base     string
	scope    changedpkgs.Scope
	results  map[string]ciparity.GateOutcome
	tailCuts map[string]bool
}

type selectionRecorder func(log io.Writer, run selectionRun)

type selectionShadow struct {
	load   func(ctx context.Context, root, base, tags string) (testselect.Input, *inputs.Fault)
	module string
	write  func(plane string, r testselect.Record) (string, error)
}

func newSelectionShadow() selectionShadow {
	loader := inputs.NewLoader()
	return selectionShadow{load: loader.Input, module: loader.Module, write: testselect.Append}
}

func (s selectionShadow) guard(log io.Writer, record selectionRecorder, run selectionRun) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(log, "[orchestrator] test selection shadow failed: %v; the verdict stands\n", r)
			if site, ok := core.RecheckSiteFrom(run.ctx); ok {
				degraded := testselect.Record{Stage: shadowStage, Cycle: site.Cycle, AuditedBase: site.AuditedBase, Scope: scopeKind(run.scope), Degraded: fmt.Sprintf("panic: %v", r)}
				s.writeRecord(log, site, degraded)
			}
		}
	}()
	record(log, run)
}

func (s selectionShadow) record(log io.Writer, run selectionRun) {
	site, ok := core.RecheckSiteFrom(run.ctx)
	if !ok {
		return
	}
	s.writeRecord(log, site, s.build(site, run))
}

func (s selectionShadow) writeRecord(log io.Writer, site core.RecheckSite, rec testselect.Record) {
	if _, err := s.write(filepath.Join(site.ProjectRoot, ".evolve"), rec); err != nil {
		fmt.Fprintf(log, "[orchestrator] test selection shadow record not written: %v; the verdict stands\n", err)
	}
}

func (s selectionShadow) build(site core.RecheckSite, run selectionRun) testselect.Record {
	rec := testselect.Record{Stage: shadowStage, Cycle: site.Cycle, AuditedBase: site.AuditedBase, Scope: scopeKind(run.scope)}
	in, fault := s.load(run.ctx, run.worktree, run.base, "")
	if fault != nil {
		rec.Whole, rec.Cause, rec.Degraded = true, fault.Cause, fault.Error()
		return rec
	}
	sel := testselect.Select(in)
	rec.Whole, rec.Cause, rec.Packages, rec.Unlisted = sel.Whole, sel.Cause, sel.Packages, sel.Unlisted
	rec.Counts = testselect.Counts(sel)
	rec.ClosureGap = testselect.ClosureGap(sel, run.scope.Enforced)
	if outcome := run.results[selectionGate]; rec.Scope != testselect.ScopeSkipped && outcome.Status == "fail" {
		rec.Escapes, rec.Unnamed = testselect.Escapes(sel, s.module, selectionReds(outcome.Reds))
		rec.TailCut = run.tailCuts[selectionGate]
	}
	return rec
}

func selectionReds(reds baseattr.Reds) testselect.Reds {
	out := testselect.Reds{Packages: reds.Packages, Unnamed: reds.Unnamed}
	for _, k := range reds.Keys {
		out.Keys = append(out.Keys, testselect.Key{Package: k.Package, Test: k.Test})
	}
	return out
}

func scopeKind(scope changedpkgs.Scope) string {
	switch {
	case scope.Full:
		return testselect.ScopeFull
	case len(scope.Packages) == 0:
		return testselect.ScopeSkipped
	}
	return testselect.ScopeScoped
}
