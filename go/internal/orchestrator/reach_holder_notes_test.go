package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
)

const (
	agyNotes    = "skills/model-notes-agy/COMPACT.md"
	claudeNotes = "skills/model-notes-claude/COMPACT.md"
)

func notesTodo(id, file string) fleet.Todo {
	return fleet.Todo{ID: id, Files: []string{file}}
}

type liveLanes struct {
	mu        sync.Mutex
	live      int
	peak      int
	gated     *gatedLaunch
	waitsSeen chan admission.Decision
}

func newLiveLanes() *liveLanes {
	return &liveLanes{gated: newGatedLaunch(), waitsSeen: make(chan admission.Decision, 16)}
}

func (l *liveLanes) pool(admitter admission.Admitter, target int) Pool {
	admitter.OnWait = func(d admission.Decision) {
		select {
		case l.waitsSeen <- d:
		default:
		}
	}
	return Pool{Target: target, Admit: AdmitByCell(admitter), Launch: l.launch, Publish: (&eventLog{}).publish}
}

func (l *liveLanes) launch(ctx context.Context, spec fleet.CycleSpec) (int, error) {
	l.mu.Lock()
	l.live++
	l.peak = max(l.peak, l.live)
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.live--
		l.mu.Unlock()
	}()
	return l.gated.launch(ctx, spec)
}

func (l *liveLanes) peakLive() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.peak
}

func nextWait(t *testing.T, l *liveLanes) admission.Decision {
	t.Helper()
	select {
	case d := <-l.waitsSeen:
		return d
	case id := <-l.gated.started:
		t.Fatalf("%s launched beside a lane that edits the same notes file", id)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the second todo to be held")
	}
	return admission.Decision{}
}

func TestNotesFile_TwoPendingTodosOnOneNotesFileAreNeverAdmittedAtOnce(t *testing.T) {
	t.Parallel()
	for name, optimistic := range map[string]bool{"reach rule": false, "optimistic rule": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lanes := newLiveLanes()
			pool := lanes.pool(admission.Admitter{Graph: importGraph(t), Optimistic: optimistic}, 2)
			done := runPool(pool, []fleet.Todo{
				notesTodo("practice-notes-first", agyNotes),
				notesTodo("practice-notes-second", agyNotes),
			})

			if first := waitStart(t, lanes.gated); first != "practice-notes-first" {
				t.Fatalf("launched %q first, want practice-notes-first", first)
			}
			held := nextWait(t, lanes)
			if held.ID != "practice-notes-second" || held.BlockedBy != "practice-notes-first" {
				t.Fatalf("held = %+v, want practice-notes-second held behind practice-notes-first", held)
			}
			lanes.gated.finish("practice-notes-first", 0)
			if second := waitStart(t, lanes.gated); second != "practice-notes-second" {
				t.Fatalf("launched %q after the first lane exited, want practice-notes-second", second)
			}
			lanes.gated.finish("practice-notes-second", 0)
			<-done
			if peak := lanes.peakLive(); peak != 1 {
				t.Errorf("peak live lanes = %d, want 1: both lanes edit %s", peak, agyNotes)
			}
		})
	}
}

func TestNotesFile_AnInFlightLaneOnANotesFileHoldsAPendingTodoOnTheSameFile(t *testing.T) {
	t.Parallel()
	admit := AdmitByCell(admission.Admitter{Graph: importGraph(t)})
	inFlight := []fleet.Todo{notesTodo("practice-notes-first", agyNotes)}
	if got := admit(inFlight, []fleet.Todo{notesTodo("practice-notes-second", agyNotes)}); got != -1 {
		t.Fatalf("admit = %d, want -1: the in-flight lane already edits %s", got, agyNotes)
	}
}

func TestNotesFile_TwoTodosOnDifferentNotesFilesStillRunTogether(t *testing.T) {
	t.Parallel()
	lanes := newLiveLanes()
	pool := lanes.pool(admission.Admitter{Graph: importGraph(t)}, 2)
	done := runPool(pool, []fleet.Todo{
		notesTodo("practice-notes-agy", agyNotes),
		notesTodo("practice-notes-claude", claudeNotes),
	})

	first, second := waitStart(t, lanes.gated), waitStart(t, lanes.gated)
	if !sameSet([]string{first, second}, []string{"practice-notes-agy", "practice-notes-claude"}) {
		t.Fatalf("launched %q and %q, want both notes todos at once", first, second)
	}
	lanes.gated.finish(first, 0)
	lanes.gated.finish(second, 0)
	<-done
	if peak := lanes.peakLive(); peak != 2 {
		t.Errorf("peak live lanes = %d, want 2: the todos edit different notes files", peak)
	}
}

func TestNotesFile_ATodoWithNoGoPathTakesAFootprintFromItsDeclaredFile(t *testing.T) {
	t.Parallel()
	admitted, waiting := admission.Admitter{Graph: importGraph(t)}.Admit(nil, []fleet.Todo{notesTodo("practice-notes-only", agyNotes)}, 1)
	if len(admitted) != 1 || len(waiting) != 0 {
		t.Fatalf("admitted = %+v, waiting = %+v, want the lone todo admitted", admitted, waiting)
	}
	cells := strings.Join(admitted[0].Cells, ",")
	if !strings.Contains(cells, agyNotes) {
		t.Errorf("cells = %q, want a cell naming the declared file %s", cells, agyNotes)
	}
}
