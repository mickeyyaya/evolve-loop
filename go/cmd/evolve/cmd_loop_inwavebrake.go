package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

const inWaveBrakePrefix = "[loop] WARN: in-wave brake: "

var errInWaveBrakeEngage = errors.New("the loop-stop brake did not engage")

type inWaveBrake struct {
	plane    wavePlaneDirs
	stage    policy.InWaveBrakeStage
	bounds   policy.FailureThresholds
	settings policy.WaveCheckinConfig
	now      func() time.Time
	warn     io.Writer
	publish  func(signalcenter.Event)
	park     func(id, reason string) error
	latched  map[string]bool
}

func (b *loopBatchCoordinator) newInWaveBrake() (*inWaveBrake, time.Duration) {
	pol := policy.LoadOrDefaults(filepath.Join(b.cfg.EvolveDir, "policy.json"), b.stderr)
	stage, err := pol.InWaveBrakeStage()
	if err != nil {
		fmt.Fprintf(b.stderr, "%s%v; the brake records at shadow\n", inWaveBrakePrefix, err)
		stage = policy.InWaveBrakeShadow
	}
	bounds := breakerFailurePolicy(b.cfg.EvolveDir, b.stderr).Thresholds
	park := b.inWavePark
	if park == nil {
		park = b.wave().Claims().Park
	}
	if b.inWaveLatched == nil {
		b.inWaveLatched = map[string]bool{}
	}
	return &inWaveBrake{
		plane:    wavePlaneDirs{root: b.cfg.ProjectRoot, evolveDir: b.cfg.EvolveDir, store: wave.NewStore(b.cfg.EvolveDir)},
		stage:    stage,
		bounds:   bounds,
		settings: pol.WaveCheckinSettings(),
		now:      b.clock,
		warn:     b.stderr,
		publish:  b.deps.Signals.Emit,
		park:     park,
		latched:  b.inWaveLatched,
	}, time.Duration(bounds.InWaveCheckIntervalSeconds) * time.Second
}

func (b *loopBatchCoordinator) startInWaveBrake(ctx context.Context) func() {
	brake, every := b.newInWaveBrake()
	newTicker := b.inWaveTicker
	if newTicker == nil {
		newTicker = realHostTicker
	}
	ticks, stopTicker := newTicker(every)
	brakeCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-brakeCtx.Done():
				return
			case <-ticks:
				brake.tick()
			}
		}
	}()
	return func() {
		cancel()
		wg.Wait()
		stopTicker()
	}
}

func (i *inWaveBrake) tick() {
	cur, ok := i.openWave()
	if !ok {
		return
	}
	read, warnings := readWaveOf(i.plane, cur)
	if len(warnings) > 0 {
		for _, w := range warnings {
			fmt.Fprintf(i.warn, "%sno verdict this tick: %s\n", inWaveBrakePrefix, w)
		}
		return
	}
	snap, err := populateWaveHealthSnapshot(i.plane, cur, read, wavehealth.Snapshot{Now: i.now(), Settings: i.settings})
	if err != nil {
		fmt.Fprintf(i.warn, "%sno verdict this tick: %v\n", inWaveBrakePrefix, err)
		return
	}
	if finding, trip := wavehealth.InWaveVerdict(snap, i.bounds); trip {
		i.act(cur.Number, finding)
	}
}

func (i *inWaveBrake) openWave() (wave.Record, bool) {
	records, err := i.plane.store.Records()
	if err != nil {
		fmt.Fprintf(i.warn, "%sno verdict this tick: %v\n", inWaveBrakePrefix, err)
		return wave.Record{}, false
	}
	if len(records) == 0 || records[len(records)-1].EndedAt != nil {
		return wave.Record{}, false
	}
	return records[len(records)-1], true
}

func (i *inWaveBrake) act(number int, finding wavehealth.InWaveFinding) {
	key := fmt.Sprintf("%d/%s", number, finding.Rule)
	if i.latched[key] {
		return
	}
	report := wavehealth.TripReport{Wave: number, Stage: i.stage, Finding: finding}
	if i.stage == policy.InWaveBrakeEnforce {
		item, ok := i.enforce(number, finding)
		if !ok {
			return
		}
		report.Item = item
	}
	i.latched[key] = true
	wavehealth.AnnounceTrip(i.publish, report)
}

func (i *inWaveBrake) enforce(number int, finding wavehealth.InWaveFinding) (string, bool) {
	if err := i.engage(); err != nil {
		fmt.Fprintf(i.warn, "%s%v; the trip retries on the next tick\n", inWaveBrakePrefix, err)
		return "", false
	}
	id, err := i.fileItem(number, finding)
	if err != nil {
		fmt.Fprintf(i.warn, "%scannot file the blocker item: %v; the brake holds and the trip retries on the next tick\n", inWaveBrakePrefix, err)
		return "", false
	}
	if err := i.park(id, finding.Evidence); err != nil {
		fmt.Fprintf(i.warn, "%scannot route %s to the console: %v; the item stays in the inbox\n", inWaveBrakePrefix, id, err)
	}
	return id, true
}

func (i *inWaveBrake) engage() error {
	brake := paths.LoopStopPath(i.plane.evolveDir)
	if rc := engageLoopStop(brake, i.now(), io.Discard, i.warn); rc != 0 {
		return fmt.Errorf("%w: %s", errInWaveBrakeEngage, brake)
	}
	return nil
}

func (i *inWaveBrake) fileItem(number int, finding wavehealth.InWaveFinding) (string, error) {
	id := fmt.Sprintf("in-wave-brake-%d-%s", number, finding.Rule)
	cycle := 0
	for _, c := range finding.Cycles {
		cycle = max(cycle, c)
	}
	h := haltRecord{
		cycle: cycle, now: i.now().UTC(),
		workspace: filepath.Join(i.plane.evolveDir, "runs", fmt.Sprintf("cycle-%d", cycle)),
		sf:        &cyclestate.SystemFailureSignal{Category: "in-wave-brake", Level: "system", Evidence: finding.Evidence, Halt: true},
	}
	story := haltNarrative{
		summary:   fmt.Sprintf("The in-wave brake engaged the loop-stop brake in wave %d (rule %s): %s", number, finding.Rule, finding.Evidence),
		rootCause: "One fault slowed the live lanes of a running wave and no ship landed. Read the abnormal-events.jsonl of the named cycles and the LOOP_ORCH_LANE_STALLED lines of the wave.",
		fix:       "Find and fix the blocking fault first. Then release the brake with: evolve loop-stop --release.",
	}
	item := h.itemBase(id, story, map[string]any{
		"weight":   weightPipelineDefect,
		"title":    fmt.Sprintf("IN-WAVE BRAKE (%s): wave %d is paused - %s", finding.Rule, number, finding.Evidence),
		"kind":     inboxbatch.KindPipelineRepair,
		"priority": priorityP0,
		"connects_to": []string{
			"docs/operations/wave-operations.md",
			h.workspace,
		},
		"notes": fmt.Sprintf("Filed by the in-wave brake at %s. Lanes: %v. Cycles: %v.", h.now.Format(time.RFC3339), finding.Lanes, finding.Cycles),
	})
	return id, atomicwrite.JSON(filepath.Join(i.plane.evolveDir, "inbox", id+".json"), item)
}
