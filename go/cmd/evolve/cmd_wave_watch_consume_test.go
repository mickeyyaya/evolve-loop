package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func channelWatcher(p wavePlane, stdout *bytes.Buffer) *waveWatcher {
	w := poolWatcher(p, stdout, &bytes.Buffer{})
	w.cur = wave.Record{Number: 82, PID: watchedLoopPID, StartedAt: waveTestClock}
	return w
}

func TestWaveWatch_ARecordWithNoSignalAndAKindThatHasNoLinePrintNothing(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	w := channelWatcher(newWavePlane(t), &stdout)
	outcome := signalItem("cycle", waveWatchEvent(signalcenter.KindPhaseOutcome, 1837, watchedLoopPID, nil))
	bare := reader.Item{Channel: "loop", Record: channel.Record{Source: "fixture"}}

	rc, ended, err := w.consume([]reader.Item{bare, outcome})

	if rc != 0 || ended || err != nil || stdout.Len() != 0 {
		t.Errorf("rc %d ended %v err %v stdout %q, want nothing printed and the watch going on", rc, ended, err, stdout.String())
	}
}

func TestWaveWatch_APhaseOrShipLineNamesEachChangeOnce(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	w := channelWatcher(newWavePlane(t), &stdout)

	_, _, err := w.consume([]reader.Item{
		phaseDispatched(1837, "build"), phaseDispatched(1837, "build"),
		phaseDispatched(1837, "audit"), phaseDispatched(1837, "build"),
		shipLanded(1837), shipLanded(1837),
	})

	want := "wave 82: cycle 1837: phase build\nwave 82: cycle 1837: phase audit\nwave 82: cycle 1837: phase build\nwave 82: cycle 1837: shipped\n"
	if err != nil || stdout.String() != want {
		t.Errorf("err %v stdout:\n%s\nwant:\n%s", err, stdout.String(), want)
	}
}

func TestWaveWatch_APoolRecordOfTheChannelAndTheStreamPrintsOnce(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	w := channelWatcher(newWavePlane(t), &stdout)

	_, _, err := w.consume([]reader.Item{laneLaunched("lane 2"), laneLaunched("lane 2")})

	if err != nil || strings.Count(stdout.String(), "lane 2") != 1 {
		t.Errorf("err %v stdout %q, want the one record printed once", err, stdout.String())
	}
}

func TestWaveWatch_AWriteFailureOnAChannelRecordEndsTheWatchWithTheIOExit(t *testing.T) {
	t.Parallel()
	for name, item := range map[string]reader.Item{
		"phase": phaseDispatched(1837, "build"), "ship": shipLanded(1837), "pool": laneLaunched("lane 2"),
		"exit": loopExited(watchedLoopPID), "lost": loopLost(watchedLoopPID, nil),
	} {
		p := newWavePlane(t)
		w := poolWatcher(p, &failingWriter{}, &bytes.Buffer{})
		w.cur = wave.Record{Number: 82, PID: watchedLoopPID, StartedAt: waveTestClock}

		_, _, err := w.consume([]reader.Item{item})

		if err == nil {
			t.Errorf("%s: no error, want the write failure", name)
		}
	}
}

func TestWaveWatch_ARunThatCannotWriteAChannelLineExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	w := poolWatcher(p, &failingWriter{}, &bytes.Buffer{})
	w.cur = wave.Record{Number: 82, RunID: "r82", PID: watchedLoopPID, LogPath: p.loopLog("r82", watchedLoopPID), StartedAt: waveTestClock}
	w.env.pidAlive = func(int) bool { return true }
	feed := &itemFeed{batches: [][]reader.Item{{phaseDispatched(1837, "build")}}}

	rc := w.watchLoop(feed)

	if rc != exitIO {
		t.Errorf("rc %d, want %d", rc, exitIO)
	}
}
