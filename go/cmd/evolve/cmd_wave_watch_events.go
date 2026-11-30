package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const exitWaveLoopLost = 21

var waveWatchChannels = []string{"loop", "cycle"}

func openWaveEvents(evolveDir string) (eventSource, error) {
	return openWaveEventsWith(newKernelWaiter, evolveDir)
}

func openWaveEventsWith(newWaiter func(*os.File) (reader.Waiter, error), evolveDir string) (eventSource, error) {
	root := paths.EventChannelsRoot(evolveDir)
	for _, name := range waveWatchChannels {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			return nil, err
		}
	}
	waiter, err := newWaiter(nil)
	if err != nil {
		return nil, err
	}
	catalog := make([]reader.Channel, len(waveWatchChannels))
	for i, name := range waveWatchChannels {
		catalog[i] = reader.Channel{Name: name}
	}
	cfg := reader.Config{Root: root, Catalog: catalog, Selectors: waveWatchChannels}
	return reader.New(cfg, reader.Ports{Waiter: waiter, StartOf: proctree.StartOf, Now: time.Now}), nil
}

func (w *waveWatcher) openEvents() eventSource {
	if w.env.openEvents == nil {
		return nil
	}
	src, err := w.env.openEvents(w.plane.evolveDir)
	if err != nil {
		w.warnOnce("the event channels give no wake (" + err.Error() + "); the watch reads again every " + waveWatchPoll.String())
		return nil
	}
	return src
}

func (w *waveWatcher) wait(src eventSource) (eventSource, []reader.Item) {
	if src == nil {
		w.env.sleep(waveWatchPoll)
		if w.eventsFailed {
			return nil, nil
		}
		return w.openEvents(), nil
	}
	items, err := src.Next(context.Background(), w.env.now().Add(waveWatchPoll))
	if err == nil || errors.Is(err, reader.ErrDeadline) {
		return src, items
	}
	w.eventsFailed = true
	w.warnOnce("the event wait failed (" + err.Error() + "); the watch reads again every " + waveWatchPoll.String())
	return nil, nil
}

func (w *waveWatcher) watchLoop(events eventSource) int {
	for {
		done, err := w.poll()
		if err != nil {
			fmt.Fprintf(w.stderr, "%s%v\n", wavePrefix, err)
			return exitIO
		}
		if done {
			return 0
		}
		var items []reader.Item
		events, items = w.wait(events)
		rc, ended, err := w.consume(items)
		if err != nil {
			fmt.Fprintf(w.stderr, "%s%v\n", wavePrefix, err)
			return exitIO
		}
		if ended {
			return rc
		}
	}
}

func (w *waveWatcher) consume(items []reader.Item) (int, bool, error) {
	for _, it := range items {
		if it.Record.Signal == nil {
			continue
		}
		rc, ended, err := w.onSignal(*it.Record.Signal)
		if err != nil || ended {
			return rc, ended, err
		}
	}
	return 0, false, nil
}

func (w *waveWatcher) onSignal(sig signalcenter.Event) (int, bool, error) {
	switch sig.Kind {
	case signalcenter.KindPhaseDispatched:
		return 0, false, w.writeFresh(wave.Event{Kind: wave.EventPhase, Cycle: sig.Cycle, Detail: sig.Phase})
	case signalcenter.KindShipLanded:
		return 0, false, w.writeFresh(wave.Event{Kind: wave.EventShipped, Cycle: sig.Cycle})
	case signalcenter.KindLoopWave:
		return 0, false, w.emitPool(sig)
	case signalcenter.KindLoopExit:
		if sig.PID != w.cur.PID {
			return 0, false, nil
		}
		return 0, true, w.printWaveEvent(wave.Event{Kind: wave.EventLoopExit})
	case signalcenter.KindLoopLost:
		if sig.Fields["pid"] != strconv.Itoa(w.cur.PID) || sig.Fields["historical"] == "true" {
			return 0, false, nil
		}
		return exitWaveLoopLost, true, w.printWaveEvent(wave.Event{Kind: wave.EventLoopLost})
	}
	return 0, false, nil
}

func (w *waveWatcher) emitPool(sig signalcenter.Event) error {
	at, _ := time.Parse(time.RFC3339Nano, sig.TS)
	if !w.cur.StartedAt.IsZero() && at.Before(w.cur.StartedAt) {
		return nil
	}
	if sig.Kind != signalcenter.KindLoopWave {
		return nil
	}
	if !sig.Severity.AtLeast(signalcenter.SeverityWarn) && !isPoolTransition(sig.Code) {
		return nil
	}
	id := fmt.Sprintf("%d.%d.%s", sig.PID, sig.Seq, sig.TS)
	if w.poolSeen[id] {
		return nil
	}
	if w.poolSeen == nil {
		w.poolSeen = map[string]bool{}
	}
	w.poolSeen[id] = true
	return w.printWaveEvent(wave.Event{Kind: wave.EventPool, Detail: poolEventDetail(sig)})
}

func (w *waveWatcher) writeFresh(e wave.Event) error {
	if !w.fresh(e) {
		return nil
	}
	return w.printWaveEvent(e)
}

func (w *waveWatcher) fresh(e wave.Event) bool {
	if e.Kind != wave.EventPhase && e.Kind != wave.EventShipped {
		return true
	}
	key := fmt.Sprintf("%s:%d", e.Kind, e.Cycle)
	if prev, ok := w.last[key]; ok && prev == e.Detail {
		return false
	}
	if w.last == nil {
		w.last = map[string]string{}
	}
	w.last[key] = e.Detail
	return true
}

func (w *waveWatcher) printWaveEvent(e wave.Event) error {
	if err := writeWaveEvent(w.stdout, w.cur.Number, e, w.asJSON); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}
