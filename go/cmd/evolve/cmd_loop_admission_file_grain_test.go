package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavemeasure"
)

func TestOrchestratorPool_FileGrainTheProductionAdmitRecordsThePairTheLaunchCarries(t *testing.T) {
	t.Parallel()
	b, _, _ := supplyCoordinator(t, t.TempDir())
	b.loadGraph = coreRouterGraph
	running, _, otherFile := evolveFilesTodos()

	p := b.orchestratorPool(policy.FleetConfig{Count: 2, PlanSource: "triage", Orchestrator: fileCellsOrchestrator(t, `["cmd/evolve"]`)}, nil, 1)
	if got := p.Admit([]fleet.Todo{running}, []fleet.Todo{otherFile}); got != 0 {
		t.Fatalf("admit of b.go beside a lane on a.go = %d, want 0", got)
	}
	var env map[string]string
	carry := orchestrator.Pool{Target: 1, Holders: p.Holders, Launch: func(_ context.Context, s fleet.CycleSpec) (int, error) {
		env = s.Env
		return 0, nil
	}}
	carry.Run(context.Background(), []fleet.Todo{otherFile})

	if env[ipcenv.FleetReachHolderKey] != "lane-a" {
		t.Errorf("launch env = %v, want %s=lane-a from the production file-grain admission", env, ipcenv.FleetReachHolderKey)
	}
}

func TestWaveStatus_FileGrainJSONAndTextShowTheFailRateOfTheWave(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	p.seedMeasuredRuns()
	ago := func(m int) time.Time { return waveTestClock.Add(-time.Duration(m) * time.Minute) }
	fileGrain, failed := string(orchestrator.CodeAdmissionFileGrain), string(orchestrator.CodeOptimisticAdmissionFailed)
	p.write(".evolve/signals.ndjson",
		waveSignalLine(ago(119), "loop.wave", "", `"width_sized":"3","desired":"4"`)+
			waveSignalLine(ago(100), "loop.wave", fileGrain, `"todo":"fg-a"`)+
			waveSignalLine(ago(99), "loop.wave", fileGrain, `"todo":"fg-b"`)+
			waveSignalLine(ago(60), "loop.wave", failed, `"todo":"fg-a"`))
	h := newWaveHarness()

	rc := h.run("status", "--json", "--project-root", p.root)

	var got waveStatusReport
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || rc != 0 {
		t.Fatalf("rc = %d, decode %v:\n%s", rc, err, h.stdout.String())
	}
	if m := got.Measures; m.FileGrainAdmissions != 2 || m.FileGrainFailures != 1 || m.FileGrainFailureRate != 0.5 || m.OptimisticAdmissions != 0 {
		t.Errorf("measures = %+v, want 1 of 2 file-grain admissions failed (0.50) and no optimistic one", m)
	}
	text := newWaveHarness()
	if rc := text.run("status", "--project-root", p.root); rc != 0 || !strings.Contains(text.stdout.String(), " · file-grain 1/2 failed (0.50)") {
		t.Errorf("rc = %d; text lacks the file-grain part:\n%s", rc, text.stdout.String())
	}
}

func TestWaveStatus_FileGrainTextPrintsTheFailCountOnlyWhenTheWaveHadFileGrainAdmissions(t *testing.T) {
	t.Parallel()
	var with, without strings.Builder
	writeWaveMeasuresText(&with, wavemeasure.Measures{WidthSized: 3, FileGrainAdmissions: 4, FileGrainFailures: 1, FileGrainFailureRate: 0.25})
	writeWaveMeasuresText(&without, wavemeasure.Measures{WidthSized: 3})

	if want := " · file-grain 1/4 failed (0.25)"; !strings.Contains(with.String(), want) {
		t.Errorf("text = %q, want it to contain %q", with.String(), want)
	}
	if strings.Contains(without.String(), "file-grain") {
		t.Errorf("text = %q, want no file-grain part without a file-grain admission", without.String())
	}
}
