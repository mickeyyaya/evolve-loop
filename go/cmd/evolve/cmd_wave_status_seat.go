package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/panestream"
	"github.com/mickeyyaya/evolve-loop/go/internal/panewatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

const waveSeatStallWindow = 10 * time.Minute

type waveSeat struct {
	Cycle   int    `json:"cycle"`
	Phase   string `json:"phase"`
	State   string `json:"state"`
	Session string `json:"session"`
}

func collectWaveSeats(evolveDir string, now time.Time) ([]waveSeat, []string) {
	return collectWaveSeatsWithDeps(evolveDir, now, defaultBridgeSessionsDeps())
}

func collectWaveSeatsWithDeps(evolveDir string, now time.Time, deps bridgeSessionsDeps) ([]waveSeat, []string) {
	seats, warnings := []waveSeat{}, []string(nil)
	for _, run := range waveLiveRuns(evolveDir, now) {
		snaps, err := panewatch.ReadAll(run.Dir)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("seat health %s: %v", run.Dir, err))
		}
		alive, listWarnings := waveSessionsAlive(snaps, deps)
		warnings = appendNew(warnings, listWarnings...)
		for _, s := range snaps {
			sessionAlive := alive(s)
			deliverable := waveDeliverableExists(run.Dir, s.Agent, s.StartedAt)
			facts := panestream.SeatFacts{
				SessionAlive:      sessionAlive,
				RunOpen:           true,
				Busy:              s.Busy,
				WaitingOnLock:     seatWaitingOnLock(s, sessionAlive, deliverable, deps.capturePane),
				DeliverableExists: deliverable,
				SinceProgress:     now.Sub(s.ProgressAt),
				StallWindow:       waveSeatStallWindow,
			}
			seats = append(seats, waveSeat{Cycle: s.Cycle, Phase: s.Agent, State: panestream.ClassifySeat(facts).String(), Session: s.Session})
		}
	}
	return seats, warnings
}

func seatWaitingOnLock(s panewatch.Snapshot, sessionAlive, deliverable bool, capture func(context.Context, string, string) (string, error)) bool {
	if capture == nil || !sessionAlive || s.Busy || deliverable {
		return false
	}
	pane, err := capture(context.Background(), s.Socket, s.Session)
	if err != nil {
		return false
	}
	return hasLockWaitNote(pane)
}

func hasLockWaitNote(pane string) bool {
	for _, line := range strings.Split(pane, "\n") {
		if strings.Contains(line, "waiting") && strings.Contains(line, verifylock.WaitNoteText) {
			return true
		}
	}
	return false
}

func waveSessionsAlive(snaps []panewatch.Snapshot, deps bridgeSessionsDeps) (func(panewatch.Snapshot) bool, []string) {
	sockets := socketsOfSnapshots(snaps)
	act := socketActivity(sockets, io.Discard, deps.tmux)
	var warnings []string
	for _, socket := range sockets {
		if act.unreachable[socket] && !act.serverGone[socket] {
			warnings = append(warnings, fmt.Sprintf("seat health: tmux socket %s unreachable, its seats keep their last known state: %v", socket, act.cause[socket]))
		}
	}
	return func(s panewatch.Snapshot) bool {
		if _, listed := act.drawn[s.Session]; listed {
			return true
		}
		return act.unreachable[s.Socket] && !act.serverGone[s.Socket]
	}, warnings
}

func appendNew(list []string, items ...string) []string {
	for _, item := range items {
		if !slices.Contains(list, item) {
			list = append(list, item)
		}
	}
	return list
}

func socketsOfSnapshots(snaps []panewatch.Snapshot) []string {
	seen := map[string]bool{}
	var sockets []string
	for _, socket := range snapshotSockets(snaps) {
		if socket != "" && !seen[socket] {
			seen[socket] = true
			sockets = append(sockets, socket)
		}
	}
	return sockets
}

func waveDeliverableExists(runDir, agent string, since time.Time) bool {
	info, err := os.Stat(filepath.Join(runDir, phasecontract.ArtifactFilename(agent)))
	return err == nil && !info.ModTime().Before(since)
}

func writeWaveSeatsText(w io.Writer, seats []waveSeat) {
	for _, s := range seats {
		fmt.Fprintf(w, "seat:    cycle %d %s %s (%s)\n", s.Cycle, s.Phase, s.State, s.Session)
	}
}
