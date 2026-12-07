//go:build acs

package cycle2830

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/storage"
	"github.com/mickeyyaya/evolve-loop/go/internal/committedset"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cycleoutcome"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover/lifecycle"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasetiming"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	retryCeiling    = 3
	itemsKey        = "prebuild_brake_items"
	windowKey       = "prebuild_brake_window_cycles"
	heldSnapshot    = "snapshot-held-by-the-item"
	firstCycle      = 2821
	itemAtCeiling   = retryCeiling - 1
	staleStateCycle = 7
)

type step struct {
	cycle  int
	item   string
	phases []phasetiming.Entry
}

type stateShape func(cycle int) core.State

type journey struct {
	root      string
	evolveDir string
	inbox     string
	center    *signalcenter.Center
	events    []signalcenter.Event
}

func newJourney(t *testing.T, items map[string]int) *journey {
	t.Helper()
	root := inboxtest.EmptyRoot(t)
	j := &journey{root: root, evolveDir: filepath.Join(root, ".evolve"), inbox: filepath.Join(root, ".evolve", "inbox"), center: signalcenter.New()}
	j.center.Subscribe(func(e signalcenter.Event) { j.events = append(j.events, e) })
	for id, failures := range items {
		path := inboxtest.WriteItem(t, j.inbox, id)
		body, err := json.Marshal(map[string]any{
			"id": id, "kind": "bug", "priority": "high", "title": "fixture item " + id, "failure_count": failures,
			"continuation": map[string]any{"snapshot_sha": heldSnapshot, "branch": "cycle-held-" + id, "cycle": 2600},
		})
		if err != nil {
			t.Fatal(err)
		}
		inboxtest.WriteFile(t, path, string(body))
	}
	return j
}

func (j *journey) leaveState(t *testing.T, shape stateShape, cycle int) {
	t.Helper()
	if shape == nil {
		return
	}
	if err := storage.New(j.evolveDir).WriteState(context.Background(), shape(cycle)); err != nil {
		t.Fatal(err)
	}
}

func (j *journey) closeOut(t *testing.T, s step, shape stateShape) {
	t.Helper()
	ws := filepath.Join(j.root, ".evolve", "runs", fmt.Sprintf("cycle-%d", s.cycle))
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := committedset.WriteRecord(j.root, committedset.Record{Cycle: s.cycle, ItemIDs: []string{s.item}}); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(s.phases)
	if err != nil {
		t.Fatal(err)
	}
	inboxtest.WriteFile(t, phasetiming.Path(ws), string(body))
	j.leaveState(t, shape, s.cycle)
	in := cycleoutcome.FailureInputsFor(j.root, j.evolveDir, ws, s.cycle, io.Discard)
	in.Ceiling, in.OnCeiling = retryCeiling, ""
	if _, err := cycleoutcome.ApplyFailure(in.WithSignals(j.center)); err != nil {
		t.Fatalf("closeout of cycle %d: %v", s.cycle, err)
	}
}

func (j *journey) run(t *testing.T, shape stateShape, steps ...step) {
	t.Helper()
	for _, s := range steps {
		j.closeOut(t, s, shape)
	}
}

func (j *journey) brakeSignals() int {
	n := 0
	for _, e := range j.events {
		if strings.Contains(strings.ToUpper(string(e.Code)), "BRAKE") {
			n++
		}
	}
	return n
}

func (j *journey) parked(id string) bool {
	_, err := lifecycle.FindFileByTaskID(filepath.Join(j.inbox, "quarantine"), id)
	return err == nil
}

func (j *journey) fields(t *testing.T, id string) map[string]any {
	t.Helper()
	loc, err := lifecycle.Locate(j.inbox, id)
	if err != nil {
		t.Fatalf("item %q is nowhere under %s: %v", id, j.inbox, err)
	}
	return inboxtest.ItemFields(t, loc.Path)
}

func (j *journey) keepsContinuation(t *testing.T, id string) bool {
	t.Helper()
	stamp, ok := j.fields(t, id)["continuation"].(map[string]any)
	return ok && stamp["snapshot_sha"] == heldSnapshot
}

func failedAt(phase, code string) []phasetiming.Entry {
	order := []string{"intent", "scout", "triage", "tdd"}
	var out []phasetiming.Entry
	for _, p := range order {
		if p == phase {
			out = append(out, phasetiming.Entry{Phase: p, Verdict: "FAIL", Diagnostics: []cyclestate.Diagnostic{
				{Severity: cyclestate.SeverityError, Code: code, Message: "phase " + p + " failed: " + code},
			}})
			return out
		}
		out = append(out, phasetiming.Entry{Phase: p, Verdict: "PASS"})
	}
	return out
}

func scoutFailure() []phasetiming.Entry  { return failedAt("scout", "SCOUT_REPORT_REJECTED") }
func triageFailure() []phasetiming.Entry { return failedAt("triage", "TRIAGE_BRIEF_REJECTED") }
func tddFailure() []phasetiming.Entry    { return failedAt("tdd", "TDD_REPORT_REJECTED") }

func advancedByFinalizeCycle(cycle int) core.State {
	return core.State{LastCycleNumber: cycle, LastAllocatedCycleNumber: cycle}
}

func neverAdvanced(int) core.State {
	return core.State{LastCycleNumber: staleStateCycle, LastAllocatedCycleNumber: staleStateCycle}
}

func sharedCauseLane() (map[string]int, []step) {
	items := map[string]int{"item-a": 0, "item-b": 0, "item-c": itemAtCeiling}
	return items, []step{
		{firstCycle, "item-a", scoutFailure()},
		{firstCycle + 1, "item-b", scoutFailure()},
		{firstCycle + 2, "item-c", scoutFailure()},
	}
}

func TestC2830_001_ThreeDistinctItemsWithOneCauseParkNothingAndRaiseOneSignal(t *testing.T) {
	items, steps := sharedCauseLane()
	j := newJourney(t, items)
	j.run(t, advancedByFinalizeCycle, steps[:2]...)
	if got := j.brakeSignals(); got != 0 {
		t.Fatalf("two distinct items with one cause raised %d brake signals, want 0", got)
	}
	j.run(t, advancedByFinalizeCycle, steps[2])
	if got := j.brakeSignals(); got != 1 {
		t.Errorf("three distinct items with one cause raised %d brake signals, want exactly 1; events seen: %v", got, j.events)
	}
	for id := range items {
		if j.parked(id) {
			t.Errorf("item %s was parked although the brake fired: a shared fault is not the fault of one item", id)
		}
	}
	if !j.parked("item-c") && !j.keepsContinuation(t, "item-c") {
		t.Errorf("the braked item lost its continuation: %v", j.fields(t, "item-c")["continuation"])
	}
}

func TestC2830_002_ThePrebuildBrakeStaysQuietWhenThePatternIsNotASharedFault(t *testing.T) {
	cases := []struct {
		name  string
		items map[string]int
		steps []step
	}{
		{
			name:  "two distinct items with one cause take the normal charge",
			items: map[string]int{"item-a": 0, "item-c": itemAtCeiling},
			steps: []step{{firstCycle, "item-a", scoutFailure()}, {firstCycle + 1, "item-c", scoutFailure()}},
		},
		{
			name:  "the same item three times is not three distinct items",
			items: map[string]int{"item-c": 0},
			steps: []step{{firstCycle, "item-c", scoutFailure()}, {firstCycle + 1, "item-c", scoutFailure()}, {firstCycle + 2, "item-c", scoutFailure()}},
		},
		{
			name:  "three items with three causes are three faults",
			items: map[string]int{"item-a": 0, "item-b": 0, "item-c": itemAtCeiling},
			steps: []step{{firstCycle, "item-a", scoutFailure()}, {firstCycle + 1, "item-b", triageFailure()}, {firstCycle + 2, "item-c", tddFailure()}},
		},
		{
			name:  "failures older than the window do not count",
			items: map[string]int{"item-a": 0, "item-b": 0, "item-c": itemAtCeiling},
			steps: []step{{firstCycle, "item-a", scoutFailure()}, {firstCycle + 1, "item-b", scoutFailure()}, {firstCycle + 40, "item-c", scoutFailure()}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			j := newJourney(t, tc.items)
			j.run(t, advancedByFinalizeCycle, tc.steps...)
			if got := j.brakeSignals(); got != 0 {
				t.Errorf("the brake raised %d signals, want 0; events seen: %v", got, j.events)
			}
			if !j.parked("item-c") {
				t.Errorf("item-c reached its retry ceiling with no shared fault and was not parked")
			}
		})
	}
}

func TestC2830_003_TheRealCloseoutFiresTheBrakeWithStateJsonAsFinalizeCycleLeavesIt(t *testing.T) {
	shapes := []struct {
		name  string
		shape stateShape
		check func(t *testing.T, root string, last int)
	}{
		{"state.json advanced to the closed cycle", advancedByFinalizeCycle, expectLastCycle},
		{"state.json stale because the failure never reached finalizeCycle", neverAdvanced, expectStaleCycle},
	}
	for _, tc := range shapes {
		t.Run(tc.name, func(t *testing.T) {
			items, steps := sharedCauseLane()
			j := newJourney(t, items)
			j.run(t, tc.shape, steps...)
			tc.check(t, j.evolveDir, steps[len(steps)-1].cycle)
			if got := j.brakeSignals(); got != 1 {
				t.Errorf("the closeout raised %d brake signals, want exactly 1; events seen: %v", got, j.events)
			}
			if j.parked("item-c") {
				t.Errorf("item-c was parked by the closeout although three distinct items share one cause")
			}
		})
	}
}

func expectLastCycle(t *testing.T, evolveDir string, last int) {
	t.Helper()
	if got := readLastCycle(t, evolveDir); got != last {
		t.Fatalf("fixture drift: state.json LastCycleNumber = %d, want %d", got, last)
	}
}

func expectStaleCycle(t *testing.T, evolveDir string, _ int) {
	t.Helper()
	if got := readLastCycle(t, evolveDir); got != staleStateCycle {
		t.Fatalf("fixture drift: state.json LastCycleNumber = %d, want %d", got, staleStateCycle)
	}
}

func readLastCycle(t *testing.T, evolveDir string) int {
	t.Helper()
	st, err := storage.New(evolveDir).ReadState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return st.LastCycleNumber
}

func TestC2830_004_ThePolicyKeysOfTheBrakeReachTheRealCloseout(t *testing.T) {
	itemsPath, window := policyPath(t, itemsKey), policyPath(t, windowKey)
	t.Run("a lower item count fires the brake on two items", func(t *testing.T) {
		j := newJourney(t, map[string]int{"item-a": 0, "item-c": itemAtCeiling})
		writePolicyKey(t, j.root, itemsPath, 2)
		j.run(t, advancedByFinalizeCycle, step{firstCycle, "item-a", scoutFailure()}, step{firstCycle + 1, "item-c", scoutFailure()})
		if got := j.brakeSignals(); got != 1 {
			t.Errorf("with %s = 2 the brake raised %d signals, want 1", itemsKey, got)
		}
		if j.parked("item-c") {
			t.Errorf("item-c was parked although the brake threshold of 2 was met")
		}
	})
	t.Run("a narrower window drops the older failures", func(t *testing.T) {
		items, _ := sharedCauseLane()
		j := newJourney(t, items)
		writePolicyKey(t, j.root, window, 5)
		j.run(t, advancedByFinalizeCycle,
			step{firstCycle, "item-a", scoutFailure()}, step{firstCycle + 1, "item-b", scoutFailure()}, step{firstCycle + 9, "item-c", scoutFailure()})
		if got := j.brakeSignals(); got != 0 {
			t.Errorf("with %s = 5 and failures 8 and 9 cycles back the brake raised %d signals, want 0", windowKey, got)
		}
		if !j.parked("item-c") {
			t.Errorf("item-c was not parked although the other failures fall outside the window")
		}
	})
}

func policyPath(t *testing.T, key string) []string {
	t.Helper()
	path, ok := findJSONKey(reflect.TypeFor[policy.Policy](), key, nil)
	if !ok {
		t.Fatalf("the policy has no key %q: the brake is not configurable", key)
	}
	return path
}

func findJSONKey(t reflect.Type, key string, trail []string) ([]string, bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, false
	}
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		next := append(append([]string{}, trail...), name)
		if name == key {
			return next, true
		}
		if found, ok := findJSONKey(t.Field(i).Type, key, next); ok {
			return found, true
		}
	}
	return nil, false
}

func writePolicyKey(t *testing.T, root string, path []string, value int) {
	t.Helper()
	doc := map[string]any{}
	cursor := doc
	for _, name := range path[:len(path)-1] {
		child := map[string]any{}
		cursor[name] = child
		cursor = child
	}
	cursor[path[len(path)-1]] = value
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	inboxtest.WritePolicy(t, root, string(body))
}
