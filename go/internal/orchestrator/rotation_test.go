package orchestrator

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/poolrotation"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func shadowPorts(integration string, first bool) *RotationPorts {
	return &RotationPorts{
		Stage:        func() (string, error) { return StageShadow, nil },
		Integration:  func() (string, error) { return integration, nil },
		FirstEnforce: func(int) (bool, error) { return first, nil },
	}
}

func rotationRecords(events *eventLog) []map[string]string {
	var out []map[string]string
	for _, e := range events.withCode(CodeRotation) {
		out = append(out, e.Fields)
	}
	return out
}

func runCappedPool(t *testing.T, p Pool) {
	t.Helper()
	g := newGatedLaunch()
	p.Launch = g.launch
	p.Target, p.MaxLanes = max(p.Target, 2), 3
	done := runPool(p, todosNamed("a", "b", "c"))
	startN(t, g, 2)
	g.finish("a", 0)
	if next := waitStart(t, g); next != "c" {
		t.Fatalf("backfill = %q, want c", next)
	}
	g.finish("b", 0)
	g.finish("c", 0)
	<-done
}

func TestRotation_AShadowPoolRecordsOneDecisionAtItsRunCapClose(t *testing.T) {
	events := &eventLog{}
	runCappedPool(t, Pool{ID: 7, Publish: events.publish, Rotation: shadowPorts("enforce", false)})

	got := rotationRecords(events)
	if len(got) != 1 {
		t.Fatalf("rotation records = %d, want 1: %v", len(got), got)
	}
	want := map[string]string{
		"pool": "7", "stage": "shadow", "applied": "false", "would_rotate": "true", "would_free": "1", "rule": "run_cap",
		"cause": "run_cap", "live_sum": "1", "width": "2", "integration": "enforce", "first_enforce_pool": "false", "deferred": "",
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("record = %v, want %v", got[0], want)
	}
}

func TestRotation_ThePoolStillDrainsAtShadow(t *testing.T) {
	events := &eventLog{}
	g := newGatedLaunch()
	p := Pool{Target: 2, MaxLanes: 3, Launch: g.launch, Publish: events.publish, Rotation: shadowPorts("enforce", false)}
	done := runPool(p, todosNamed("a", "b", "c", "d"))
	startN(t, g, 2)
	g.finish("a", 0)
	waitStart(t, g)
	g.finish("b", 0)
	g.finish("c", 0)
	results := <-done
	if results[3].Status() == fleet.LaneOK {
		t.Fatalf("result d = %+v, want the pool to leave d unlaunched: the run cap closed it and shadow admits nothing", results[3])
	}
	if got := len(events.withCode(CodeLaneBackfilled)); got != 1 {
		t.Errorf("backfills = %d, want 1: shadow must not admit past the cap", got)
	}
}

func TestRotation_AtStageOffTheTrackerWatchesButNoRecordIsWritten(t *testing.T) {
	events := &eventLog{}
	off := shadowPorts("enforce", false)
	off.Stage = func() (string, error) { return "off", nil }
	runCappedPool(t, Pool{Publish: events.publish, Rotation: off})
	if got := rotationRecords(events); len(got) != 0 {
		t.Fatalf("records at stage off = %v, want none", got)
	}
	if got := events.withCode(CodeRotationPortFailed); len(got) != 0 {
		t.Fatalf("a port failure at stage off: %v", got)
	}
}

func TestRotation_APoolWithNoPortsWritesNoRecord(t *testing.T) {
	events := &eventLog{}
	runCappedPool(t, Pool{Publish: events.publish})
	if got := rotationRecords(events); len(got) != 0 {
		t.Fatalf("records = %v, want none", got)
	}
}

func TestRotation_TheStageIsReadAtTheCloseNotAtThePoolStart(t *testing.T) {
	events := &eventLog{}
	stage := "off"
	ports := shadowPorts("enforce", false)
	ports.Stage = func() (string, error) { return stage, nil }
	g := newGatedLaunch()
	done := runPool(Pool{Target: 2, MaxLanes: 3, Launch: g.launch, Publish: events.publish, Rotation: ports}, todosNamed("a", "b", "c"))
	startN(t, g, 2)
	stage = "shadow"
	g.finish("a", 0)
	waitStart(t, g)
	g.finish("b", 0)
	g.finish("c", 0)
	<-done
	got := rotationRecords(events)
	if len(got) != 1 || got[0]["stage"] != "shadow" {
		t.Fatalf("records = %v, want one with stage shadow", got)
	}
}

func TestRotation_AFailedPortWritesOneWarnAndNoRecord(t *testing.T) {
	cases := map[string]func(*RotationPorts){
		"stage": func(r *RotationPorts) { r.Stage = func() (string, error) { return "", errors.New("policy: no load") } },
		"integration": func(r *RotationPorts) {
			r.Integration = func() (string, error) { return "", errors.New("policy: no load") }
		},
		"first_enforce": func(r *RotationPorts) {
			r.FirstEnforce = func(int) (bool, error) { return false, errors.New("wave record unreadable") }
		},
	}
	for port, breakPort := range cases {
		events := &eventLog{}
		ports := shadowPorts("enforce", false)
		breakPort(ports)
		runCappedPool(t, Pool{ID: 4, Publish: events.publish, Rotation: ports})

		if got := rotationRecords(events); len(got) != 0 {
			t.Errorf("%s: records = %v, want none", port, got)
		}
		warns := events.withCode(CodeRotationPortFailed)
		if len(warns) != 1 {
			t.Fatalf("%s: warnings = %d, want 1", port, len(warns))
		}
		w := warns[0]
		if w.Severity != signalcenter.SeverityWarn || w.Fields["port"] != port || w.Fields["pool"] != "4" || w.Fields["error"] == "" {
			t.Errorf("%s: warning = %+v, want severity WARN with fields port, pool and error", port, w)
		}
	}
}

func TestRotation_ThePortsAreNotCalledBeforeTheFirstClose(t *testing.T) {
	calls := 0
	ports := shadowPorts("enforce", false)
	ports.Stage = func() (string, error) { calls++; return StageShadow, nil }
	g := newGatedLaunch()
	done := runPool(Pool{Target: 2, MaxLanes: 5, Launch: g.launch, Rotation: ports}, todosNamed("a", "b"))
	startN(t, g, 2)
	g.finish("a", 0)
	g.finish("b", 0)
	<-done
	if calls != 0 {
		t.Fatalf("the stage port ran %d times in a pool that never closed by a cause", calls)
	}
}

func transitionPool(events *eventLog, ports *RotationPorts) Pool {
	return Pool{ID: 9, Publish: events.publish, Rotation: ports, tracker: new(poolrotation.Tracker)}
}

func TestRotation_APoolThatOpensAgainRecordsItsNextClose(t *testing.T) {
	events := &eventLog{}
	p := transitionPool(events, shadowPorts("enforce", false))
	p.transition(fleet.PoolTransition{Kind: fleet.PoolIdle, Live: 2, Target: 5, Width: 5, Held: true})
	p.transition(fleet.PoolTransition{Kind: fleet.PoolIdle, Live: 2, Target: 5, Width: 5, Held: true})
	p.transition(fleet.PoolTransition{Kind: fleet.PoolLaunched, Todo: "x", Live: 3, Target: 5, Width: 5})
	p.transition(fleet.PoolTransition{Kind: fleet.PoolIdle, Live: 3, Target: 5, Width: 5, Capped: true})

	got := rotationRecords(events)
	if len(got) != 2 {
		t.Fatalf("records = %d, want 2: %v", len(got), got)
	}
	if got[0]["cause"] != "disk_floor" || got[0]["rule"] != "stop" || got[0]["would_rotate"] != "false" {
		t.Errorf("first record = %v, want cause disk_floor, rule stop", got[0])
	}
	if got[1]["cause"] != "run_cap" || got[1]["rule"] != "run_cap" || got[1]["would_rotate"] != "true" || got[1]["would_free"] != "2" {
		t.Errorf("second record = %v, want cause run_cap, rule run_cap, 2 free", got[1])
	}
}

func TestRotation_TheRecordNamesTheRuleOfTheIntegrationInputs(t *testing.T) {
	cases := map[string]struct {
		integration string
		first       bool
		rule        string
	}{
		"integration in shadow":      {"shadow", false, poolrotation.RuleIntegrationNotEnforce},
		"the first enforce pool":     {"enforce", true, poolrotation.RuleFirstEnforcePool},
		"both inputs name the stage": {"shadow", true, poolrotation.RuleIntegrationNotEnforce},
	}
	for name, c := range cases {
		events := &eventLog{}
		p := transitionPool(events, shadowPorts(c.integration, c.first))
		p.transition(fleet.PoolTransition{Kind: fleet.PoolIdle, Live: 1, Target: 5, Width: 5, Capped: true})
		got := rotationRecords(events)
		if len(got) != 1 || got[0]["rule"] != c.rule || got[0]["would_rotate"] != "false" || got[0]["would_free"] != "0" ||
			got[0]["integration"] != c.integration || got[0]["first_enforce_pool"] != strconv.FormatBool(c.first) {
			t.Errorf("%s: records = %v, want one drain with rule %s", name, got, c.rule)
		}
	}
}

func TestRotation_TheFirstEnforcePortGetsThePoolID(t *testing.T) {
	events := &eventLog{}
	ports := shadowPorts("enforce", false)
	var asked []int
	ports.FirstEnforce = func(id int) (bool, error) { asked = append(asked, id); return false, nil }
	p := transitionPool(events, ports)
	p.transition(fleet.PoolTransition{Kind: fleet.PoolIdle, Live: 1, Target: 5, Width: 5, Capped: true})
	if !reflect.DeepEqual(asked, []int{9}) {
		t.Fatalf("the port was asked for %v, want the pool id 9", asked)
	}
}

func TestRotation_AMoreSevereCloseWinsTheCause(t *testing.T) {
	events := &eventLog{}
	p := transitionPool(events, shadowPorts("enforce", false))
	p.sysHalt = new(atomic.Bool)
	p.sysHalt.Store(true)
	p.transition(fleet.PoolTransition{Kind: fleet.PoolIdle, Live: 1, Target: 5, Width: 5, Capped: true, Stopped: true, Held: true})
	got := rotationRecords(events)
	if len(got) != 1 || got[0]["cause"] != "system_halt" {
		t.Fatalf("records = %v, want cause system_halt", got)
	}
}

func TestRotation_AWidthUnderTheTargetBoundsTheFreeSlots(t *testing.T) {
	events := &eventLog{}
	g := newGatedLaunch()
	p := Pool{Target: 5, Concurrency: 2, MaxLanes: 3, Launch: g.launch, Publish: events.publish, Rotation: shadowPorts("enforce", false)}
	done := runPool(p, todosNamed("a", "b", "c"))
	startN(t, g, 2)
	g.finish("a", 0)
	waitStart(t, g)
	g.finish("b", 0)
	g.finish("c", 0)
	<-done
	got := rotationRecords(events)
	if len(got) != 1 || got[0]["width"] != "2" || got[0]["would_free"] != "1" {
		t.Fatalf("records = %v, want width 2 and 1 free slot, not the target of 5", got)
	}
}

func TestRotation_TheCloseWordsAreTheIdleCauseWords(t *testing.T) {
	pairs := map[poolrotation.Close]IdleCause{
		poolrotation.CloseRunCap:       CauseRunCap,
		poolrotation.CloseOperatorStop: CauseOperatorStop,
		poolrotation.CloseSystemHalt:   CauseSystemHalt,
		poolrotation.CloseDiskFloor:    CauseDiskFloor,
	}
	for c, cause := range pairs {
		if string(c) != string(cause) {
			t.Errorf("close %q and idle cause %q differ", c, cause)
		}
	}
}

func TestRotation_TheKindWordsAreTheTransitionKinds(t *testing.T) {
	pairs := map[string]fleet.PoolTransitionKind{
		poolrotation.KindLaunched:   fleet.PoolLaunched,
		poolrotation.KindBackfilled: fleet.PoolBackfilled,
		poolrotation.KindIdle:       fleet.PoolIdle,
		poolrotation.KindHeld:       fleet.PoolHeld,
		poolrotation.KindExited:     fleet.PoolExited,
		poolrotation.KindResupplied: fleet.PoolResupplied,
		poolrotation.KindFloorHold:  fleet.PoolFloorHold,
	}
	for word, kind := range pairs {
		if word != string(kind) {
			t.Errorf("tracker word %q and transition kind %q differ", word, kind)
		}
	}
}

func TestRotation_TheCodesAreRegisteredToTheLoopModule(t *testing.T) {
	for _, code := range []signalcenter.Code{CodeRotation, CodeRotationPortFailed} {
		if m, ok := signalcenter.IsRegistered(code); !ok || m != signalcenter.ModuleLoop {
			t.Errorf("IsRegistered(%q) = %q, %v, want the loop module", code, m, ok)
		}
	}
	if string(CodeRotation) != "LOOP_ORCH_ROTATION" || string(CodeRotationPortFailed) != "LOOP_ORCH_ROTATION_PORT_FAILED" {
		t.Errorf("codes = %q and %q", CodeRotation, CodeRotationPortFailed)
	}
}

func streamLines(t *testing.T, events []signalcenter.Event, keep func(signalcenter.Event) bool) string {
	t.Helper()
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "signals.ndjson")
	var body []byte
	for i, e := range events {
		e.TS = start.Add(time.Duration(i) * time.Minute).Format(time.RFC3339Nano)
		e.PID = 1
		if !keep(e) {
			continue
		}
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		body = append(body, append(line, '\n')...)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRotation_TheRecordChangesNoSlotSampleAndNoIdleReading(t *testing.T) {
	events := &eventLog{}
	runCappedPool(t, Pool{Publish: events.publish, Rotation: shadowPorts("enforce", false)})
	events.mu.Lock()
	all := append([]signalcenter.Event(nil), events.events...)
	events.mu.Unlock()

	withRecords := streamLines(t, all, func(signalcenter.Event) bool { return true })
	without := streamLines(t, all, func(e signalcenter.Event) bool { return e.Code != CodeRotation })
	if !fileHasCode(t, withRecords, string(CodeRotation)) {
		t.Fatal("the stream holds no rotation record")
	}
	a, _, err := lanetime.ReadStream(withRecords)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := lanetime.ReadStream(without)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Samples) == 0 || !reflect.DeepEqual(a.Samples, b.Samples) {
		t.Fatalf("samples differ:\nwith    %+v\nwithout %+v", a.Samples, b.Samples)
	}
	from, to := a.Samples[0].At, a.Samples[len(a.Samples)-1].At.Add(time.Minute)
	if !reflect.DeepEqual(lanetime.IdleUse(a.Samples, from, to), lanetime.IdleUse(b.Samples, from, to)) ||
		!reflect.DeepEqual(lanetime.SlotUse(a.Samples, from, to, time.Time{}), lanetime.SlotUse(b.Samples, from, to, time.Time{})) {
		t.Fatal("IdleUse or SlotUse changed with the rotation record")
	}
}

func TestRotation_TheRecordHasNoLiveAndNoTargetField(t *testing.T) {
	events := &eventLog{}
	runCappedPool(t, Pool{Publish: events.publish, Rotation: shadowPorts("enforce", false)})
	got := rotationRecords(events)
	if len(got) != 1 {
		t.Fatalf("records = %v", got)
	}
	for _, banned := range []string{"live", "target"} {
		if _, ok := got[0][banned]; ok {
			t.Errorf("the record holds the field %q: lanetime would read it as a slot sample", banned)
		}
	}
}

func fileHasCode(t *testing.T, path, code string) bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(raw), `"code":"`+code+`"`)
}
