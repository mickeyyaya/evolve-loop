package ship

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/testverdict"
	"github.com/mickeyyaya/evolve-loop/go/internal/tierreuse"
)

func tallyEvents(events []signalcenter.Event) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range events {
		if e.Code == CodeScanShadowTally {
			out = append(out, e)
		}
	}
	return out
}

func TestT0CacheReason_SplitsAllFourReasonsInPrecedenceOrder(t *testing.T) {
	t.Parallel()
	repo := purityFixture(t)
	listed := purityModule + "/" + strings.TrimPrefix(repoContractSelections[0].Package, "./")
	center := signalcenter.New()
	s := purityShadow(filepath.Join(t.TempDir(), shadowStoreDir), center)
	s.begin(context.Background(), repo)
	s.observe(packOutcome{pkgs: []tierreuse.Result{
		{Package: puritySafe, Passed: true, Tags: []string{"integration"}},
		{Package: listed, Passed: true, Tags: []string{"acs"}},
		{Package: listed, Passed: true},
		green(purityGit),
		green(purityNotThere),
	}})
	s.finish()

	got := tallyEvents(center.Recent())
	if len(got) != 1 {
		t.Fatalf("tally events = %+v, want 1", got)
	}
	f := got[0].Fields
	if f["gate"] != "ship" || f["packages"] != "5" || f["uncacheable"] != "5" ||
		f["uncacheable_tags"] != "2" || f["uncacheable_hand_listed"] != "1" ||
		f["uncacheable_impure"] != "1" || f["uncacheable_unknown"] != "1" {
		t.Fatalf("tally fields = %+v, want 5/5 with 2,1,1,1", f)
	}
}

func TestT0CacheReason_FloorRecorderEmitsTallyWithBuildFloorGate(t *testing.T) {
	t.Parallel()
	repo := purityFixture(t)
	center := signalcenter.New()
	rec := newFloorRecorder(testverdict.NewStore(filepath.Join(t.TempDir(), shadowStoreDir), time.Now), sysexec.DefaultRunner, testLimits)
	rec.signals, rec.cycle = center, 55
	ctx := context.Background()
	var notes strings.Builder

	_, _, _ = runRecordedPack(ctx, rec, repo, func(context.Context, string, packLog) packOutcome {
		return packOutcome{pkgs: []tierreuse.Result{green(puritySafe), green(purityGit), green(purityNotThere)}}
	}, &notes)

	got := tallyEvents(center.Recent())
	if len(got) != 1 {
		t.Fatalf("tally events = %+v, want 1", got)
	}
	e := got[0]
	if e.Cycle != 55 || e.Module != signalcenter.ModuleShip || e.Severity != signalcenter.SeverityInfo {
		t.Fatalf("event header = %+v", e)
	}
	if e.Fields["gate"] != "build-floor" || e.Fields["packages"] != "3" || e.Fields["uncacheable"] != "2" ||
		e.Fields["uncacheable_impure"] != "1" || e.Fields["uncacheable_unknown"] != "1" {
		t.Fatalf("tally fields = %+v", e.Fields)
	}
}

func TestT0CacheReason_ShipScanEmitsTallyWithShipGate(t *testing.T) {
	t.Parallel()
	repo := shadowFixture(t)
	center := signalcenter.New()
	run := scanOnce(t, repo, shadowFor(filepath.Join(t.TempDir(), shadowStoreDir), center), center)
	if run.err != nil {
		t.Fatalf("scan: %v", run.err)
	}
	got := tallyEvents(run.events)
	if len(got) != 1 || got[0].Fields["gate"] != "ship" || got[0].Fields["packages"] != "2" || got[0].Fields["uncacheable"] != "0" {
		t.Fatalf("ship tally = %+v", got)
	}
}

func TestT0CacheReason_FloorRecorderWithoutRootCountsPackagesUnknown(t *testing.T) {
	t.Parallel()
	center := signalcenter.New()
	rec := newFloorRecorder(testverdict.NewStore(filepath.Join(t.TempDir(), shadowStoreDir), time.Now), healthyTools().run, testLimits)
	rec.signals = center
	rec.cycle = 9
	rec.observe(packOutcome{pkgs: []tierreuse.Result{green("p/no-root")}})
	rec.note(io.Discard)
	got := tallyEvents(center.Recent())
	if len(got) != 1 || got[0].Fields["uncacheable_unknown"] != "1" || got[0].Fields["uncacheable"] != "1" {
		t.Fatalf("without root, package purity is unknown: %+v", got)
	}
}

func TestT0CacheReason_NilSignalsInFloorRecorderDoesNotPanic(t *testing.T) {
	t.Parallel()
	rec := newFloorRecorder(testverdict.NewStore(filepath.Join(t.TempDir(), shadowStoreDir), time.Now), healthyTools().run, testLimits)
	rec.pureFn = alwaysPure
	var notes strings.Builder
	_, _, err := runRecordedPack(context.Background(), rec, t.TempDir(), func(context.Context, string, packLog) packOutcome {
		return packOutcome{pkgs: []tierreuse.Result{green("p/a")}}
	}, &notes)
	if err != nil || !strings.Contains(notes.String(), "[build-floor] verdict store:") {
		t.Fatalf("err=%v notes=%q", err, notes.String())
	}
}
