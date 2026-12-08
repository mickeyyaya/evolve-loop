package wave

import (
	"fmt"
	"slices"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipjournal"
)

type shipWindow struct {
	from, to time.Time
	open     bool
}

func newShipWindow(from, to time.Time) shipWindow {
	return shipWindow{from: from.Truncate(time.Second), to: to.Truncate(time.Second), open: to.IsZero()}
}

func (w shipWindow) holds(at time.Time) bool {
	at = at.Truncate(time.Second)
	return !at.Before(w.from) && (w.open || at.Before(w.to))
}

func ShipsIn(root, stage string, from, to time.Time) ([]int, []ReadFailure) {
	times, failures := shipTimesByCycle(root, stage, from, to)
	return idsOf(times), failures
}

func idsOf(byCycle map[int]time.Time) []int {
	ids := make(map[int]bool, len(byCycle))
	for id := range byCycle {
		ids[id] = true
	}
	return sortedKeys(ids)
}

func timesOf(byCycle map[int]time.Time) []time.Time {
	times := make([]time.Time, 0, len(byCycle))
	for _, at := range byCycle {
		times = append(times, at)
	}
	slices.SortFunc(times, func(a, b time.Time) int { return a.Compare(b) })
	return times
}

func shipTimesByCycle(root, stage string, from, to time.Time) (map[int]time.Time, []ReadFailure) {
	w := newShipWindow(from, to)
	if stage == policy.FleetIntegrationEnforce {
		return mergedIn(root, w)
	}
	return landedIn(paths.EvolveDirOf(root), w)
}

func landedIn(evolveDir string, w shipWindow) (map[int]time.Time, []ReadFailure) {
	ids := map[int]time.Time{}
	path := shipjournal.Path(evolveDir)
	j, err := shipjournal.Read(path)
	if err != nil {
		return ids, []ReadFailure{{Path: path, Err: err}}
	}
	var failures []ReadFailure
	failures = appendFailure(failures, path, j.Strict())
	for _, e := range j.Entries {
		if e.Class != shipjournal.ClassCycle || e.Cycle <= 0 {
			continue
		}
		at, bad := landedAt(evolveDir, e)
		failures = append(failures, bad...)
		if !at.IsZero() && w.holds(at) {
			ids[e.Cycle] = at
		}
	}
	return ids, failures
}

func landedAt(evolveDir string, e shipjournal.Entry) (time.Time, []ReadFailure) {
	path := shipjournal.Path(evolveDir)
	journaled, ok := e.Time()
	if !ok {
		return time.Time{}, []ReadFailure{{Path: path, Err: fmt.Errorf("entry %s of cycle %d has the stamp %q", e.SHA, e.Cycle, e.TS)}}
	}
	intentPath := landing.IntentPath(evolveDir, e.Cycle)
	in, found, err := landing.ReadIntent(intentPath)
	if err != nil {
		return time.Time{}, []ReadFailure{{Path: intentPath, Err: err}}
	}
	if !found || in.Status != landing.IntentComplete || in.CommitSHA != e.SHA {
		return time.Time{}, nil
	}
	if in.CompletedAt == "" {
		return journaled, nil
	}
	completed, ok := in.Completed()
	if !ok {
		return time.Time{}, []ReadFailure{{Path: intentPath, Err: fmt.Errorf("completed_at %q is not a time", in.CompletedAt)}}
	}
	return completed, nil
}

func mergedIn(root string, w shipWindow) (map[int]time.Time, []ReadFailure) {
	ids := map[int]time.Time{}
	store := integration.FileWaveStore{Root: root}
	var failures []ReadFailure
	for _, pool := range store.Pools() {
		rec, _, err := store.Read(pool)
		if err != nil {
			failures = append(failures, ReadFailure{Path: integration.WaveRecordPath(root, pool), Err: err})
			continue
		}
		for cycle, at := range mergedAt(rec) {
			if w.holds(at) {
				ids[cycle] = at
			}
		}
	}
	return ids, failures
}

func mergedAt(rec integration.WaveRecord) map[int]time.Time {
	out := map[int]time.Time{}
	for cycle, m := range rec.Members {
		if m.Status != integration.MemberMerged || !m.Landed {
			continue
		}
		for _, d := range rec.Decisions {
			if slices.Contains(d.Flush, cycle) && d.At.After(out[cycle]) {
				out[cycle] = d.At
			}
		}
	}
	return out
}
