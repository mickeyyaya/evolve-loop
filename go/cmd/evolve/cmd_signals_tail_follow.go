package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/filter"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const signalsChannel = "signals"

func runFollowTail(ctx context.Context, opts tailOptions, env tailEnv, stdout, stderr io.Writer) int {
	open := env.OpenEvents
	if open == nil {
		open = kernelTailEvents(opts, defaultEventsWatchEnv(), stdout, stderr)
	}
	src, err := open(paths.EvolveDirOf(env.ProjectRoot))
	if err != nil {
		fmt.Fprintf(stderr, "signals tail: %v\n", err)
		return exitIO
	}
	t := &signalsTail{opts: opts, stdout: stdout, stderr: stderr, pending: liveWaveLanes(opts, env.ProjectRoot)}
	for {
		items, err := src.Next(ctx, time.Time{})
		if ctx.Err() != nil {
			return 0
		}
		if err != nil {
			fmt.Fprintf(stderr, "signals tail: %v\n", err)
			return exitIO
		}
		done, rc := t.followBatch(items)
		if done {
			return rc
		}
	}
}

func (t *signalsTail) followBatch(items []reader.Item) (bool, int) {
	for _, it := range items {
		for _, e := range channelSignals(it.Channel, []channel.Record{it.Record}, t.stderr) {
			if t.opts.cycle > 0 && e.Cycle != t.opts.cycle {
				continue
			}
			if err := t.printEvents([]signalcenter.Event{e}); err != nil {
				fmt.Fprintf(t.stderr, "signals tail: write: %v\n", err)
				return true, exitIO
			}
			if e.Kind == signalcenter.KindCycleSealed && t.sealEnds(e.Cycle) {
				return true, 0
			}
		}
	}
	return false, 0
}

func liveWaveLanes(opts tailOptions, project string) map[int]bool {
	if opts.cycle > 0 {
		return nil
	}
	return liveTailCycles(filepath.Join(paths.EvolveDirOf(project), "runs"))
}

func (t *signalsTail) sealEnds(cycle int) bool {
	if t.opts.cycle > 0 {
		return true
	}
	if !t.pending[cycle] {
		return false
	}
	delete(t.pending, cycle)
	return len(t.pending) == 0
}

func kernelTailEvents(opts tailOptions, env eventsWatchEnv, stdout, stderr io.Writer) func(string) (eventSource, error) {
	return func(evolveDir string) (eventSource, error) {
		ev := env.events
		if ev.Channels == nil {
			ev = policy.LoadForEvents(paths.PolicyPath(evolveDir), stderr).EventsConfig()
		}
		channels, err := eventCatalog(ev, filter.RegisteredCatalog())
		if err != nil {
			return nil, err
		}
		output, _ := stdout.(*os.File)
		waiter, err := env.waiter(output)
		if err != nil {
			return nil, err
		}
		selector, since := signalsChannel, reader.Since{}
		if opts.channel != "" {
			selector = opts.channel
		}
		if opts.channel != "" || opts.cycle > 0 {
			since, _ = reader.ParseSince("all")
		}
		cfg := reader.Config{Root: paths.EventChannelsRoot(evolveDir), Catalog: channels, Selectors: []string{selector}, Since: since}
		return reader.New(cfg, reader.Ports{Waiter: waiter, StartOf: env.startOf, Now: time.Now}), nil
	}
}
