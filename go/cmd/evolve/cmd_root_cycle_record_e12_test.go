package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/rootwire"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type recordedSignal struct {
	Seq      uint64
	Kind     signalcenter.Kind
	Reason   string
	Cycle    int
	Code     signalcenter.Code
	Severity signalcenter.Severity
	Phase    string
}

func recordedOf(e signalcenter.Event) recordedSignal {
	return recordedSignal{Seq: e.Seq, Kind: e.Kind, Reason: e.Reason, Cycle: e.Cycle, Code: e.Code, Severity: e.Severity, Phase: e.Phase}
}

func TestCycleRecord_EqualsTheSignalsChannelForTheCycle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	signals, closeSignals := newRoleSignalCenterWithAttach(roleCycle, root, evolveDir, io.Discard, rootwire.Attach)

	signals.Emit(rootEvent(signalcenter.ModuleOrchestrator, signalcenter.KindPhaseDispatched, 4))
	signals.Emit(rootEvent(signalcenter.ModuleLoop, signalcenter.KindLoopWave, 0))
	signals.Emit(signalcenter.Event{Cycle: 4, Module: signalcenter.ModuleSignalCenter, Origin: "Test.emit", Kind: signalcenter.KindSinkDropped,
		Severity: signalcenter.SeverityWarn, Code: signalcenter.CodeSinkDropped, Reason: "a warning", Fields: map[string]string{"a": "b"}})
	signals.Emit(rootEvent(signalcenter.ModuleOrchestrator, signalcenter.KindPhaseOutcome, 4))
	signals.Emit(rootEvent(signalcenter.ModuleOrchestrator, signalcenter.KindPhaseOutcome, 5))
	signals.Emit(rootEvent(signalcenter.ModuleOrchestrator, signalcenter.KindCycleSealed, 4))
	closeSignals()

	var record []recordedSignal
	for _, e := range normalizedLines(t, filepath.Join(core.RunWorkspacePath(root, 4), signalcenter.StreamFileName)) {
		record = append(record, recordedOf(e))
	}
	var channelOfCycle []recordedSignal
	for _, r := range channelRecords(t, evolveDir, "signals") {
		if r.Signal.Cycle == 4 {
			channelOfCycle = append(channelOfCycle, recordedOf(*r.Signal))
		}
	}
	if len(record) != 4 || !slices.Equal(record, channelOfCycle) {
		t.Errorf("the cycle record and the signals channel of cycle 4 differ:\nrecord  %+v\nchannel %+v", record, channelOfCycle)
	}
}
