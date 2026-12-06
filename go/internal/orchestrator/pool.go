package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/poolrotation"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const SystemFailureHaltExit = 4

const ParkReason = "deadline twice"

const releaseReason = "orchestrator: the lane passed its lease deadline and was stopped"

type Claims interface {
	Release(todo, reason string) error
	Park(todo, reason string) error
}

type Admit func(inFlight, pending []fleet.Todo) int

type Pool struct {
	Target        int
	MinLanes      int
	Concurrency   int
	MaxLanes      int
	Admit         Admit
	Freshen       func(fleet.CycleSpec) (fleet.CycleSpec, bool)
	Launch        fleet.LaunchFn
	Leases        *Leases
	Claims        Claims
	Reap          func(Lane)
	Locate        func(Lane) (int, bool)
	Publish       Publish
	Halted        func() bool
	Intake        *Intake
	Stage         string
	Window        *Window
	Resupply      func(held []fleet.Todo) []fleet.Todo
	Holders       *ReachHolders
	FamilyHolds   *FamilyHolds
	Phases        *LanePhases
	Benched       func() bool
	Hold          fleet.Hold
	LiveWidthFile string
	ID            int
	Rotation      *RotationPorts

	sysHalt *atomic.Bool
	tracker *poolrotation.Tracker
}

var transitionCodes = map[fleet.PoolTransitionKind]signalcenter.Code{
	fleet.PoolLaunched:   CodeLaneLaunched,
	fleet.PoolExited:     CodeLaneExited,
	fleet.PoolBackfilled: CodeLaneBackfilled,
	fleet.PoolIdle:       CodePoolIdle,
	fleet.PoolHeld:       CodePoolHeld,
	fleet.PoolResupplied: CodePoolResupplied,
	fleet.PoolFloorHold:  CodePoolFloorHold,
}

var errIntakeNeedsAdmit = errors.New("orchestrator: a pool with an intake needs an admit function: the freed cells and the limit act through it")

func (p Pool) Run(ctx context.Context, backlog []fleet.Todo) []fleet.Result {
	if p.Intake != nil && p.Admit == nil {
		return refusedResults(len(backlog), errIntakeNeedsAdmit)
	}
	in := p.Intake
	if in == nil {
		in = NewIntake(max(p.Target, 1))
	}
	next := p.Admit
	if next != nil && p.Holders != nil {
		next = p.Holders.gate(next)
	}
	if next != nil {
		next = in.Gate(next)
	}
	if p.Phases != nil {
		p.Phases.bind(in)
	}
	p.sysHalt = new(atomic.Bool)
	p.tracker = new(poolrotation.Tracker)
	live := new(atomic.Int64)
	launch := p.Launch
	if p.Leases != nil {
		launch = p.Leases.Watch(p.Launch, p.recover)
	}
	launch = p.watchSystemHalt(launch, live)
	cfg := fleet.PoolConfig{Target: p.Target, Concurrency: p.Concurrency, MaxLaunches: p.MaxLanes, LiveWidthFile: p.LiveWidthFile,
		Halted: func() bool { return p.systemHalted() || in.Stopped() || (p.Halted != nil && p.Halted()) },
		Next:   next, Kick: in.Wake(), Window: p.admissionWindow(), Resupply: p.Resupply, Hold: p.Hold,
		Prepare: func(td fleet.Todo, spec fleet.CycleSpec) (fleet.CycleSpec, bool) {
			in.Hold(td.ID)
			prepared, ok := p.prepare(td, spec)
			if ok {
				live.Add(1)
			}
			return prepared, ok
		}}
	return fleet.RunPool(ctx, cfg, backlog, launch, p.transition)
}

func (p Pool) systemHalted() bool {
	return p.sysHalt != nil && p.sysHalt.Load()
}

func (p Pool) watchSystemHalt(launch fleet.LaunchFn, live *atomic.Int64) fleet.LaunchFn {
	if launch == nil {
		return nil
	}
	return func(ctx context.Context, spec fleet.CycleSpec) (int, error) {
		code, err := launch(ctx, spec)
		remaining := live.Add(-1)
		if code == SystemFailureHaltExit && p.sysHalt.CompareAndSwap(false, true) {
			todo := strings.Join(spec.Scope, ",")
			p.Publish.emit("Pool.Run", CodeHaltDraining, signalcenter.SeverityIncident,
				"lane "+todo+" exited with the system-failure halt code: the pool stops its backfill and drains",
				map[string]string{"todo": todo, "rc": strconv.Itoa(code), "cause": string(CauseSystemHalt), "live": strconv.FormatInt(max(remaining, 0), 10)})
		}
		return code, err
	}
}

func refusedResults(n int, err error) []fleet.Result {
	results := make([]fleet.Result, n)
	for i := range results {
		results[i] = fleet.Result{Index: i, ExitCode: -1, Err: err}
	}
	return results
}

func (p Pool) admissionWindow() func() int {
	if p.Window == nil || p.Stage != StageEnforce {
		return nil
	}
	return p.Window.Size
}

func (p Pool) prepare(td fleet.Todo, spec fleet.CycleSpec) (fleet.CycleSpec, bool) {
	if p.Freshen != nil {
		fresh, ok := p.Freshen(spec)
		if !ok {
			p.FamilyHolds.forget(td.ID)
			return fresh, false
		}
		spec = fresh
	}
	return p.carryReachHolder(td, spec), true
}

func (p Pool) transition(t fleet.PoolTransition) {
	fields := map[string]string{"live": strconv.Itoa(t.Live), "target": strconv.Itoa(t.Target)}
	if t.Kind == fleet.PoolFloorHold {
		fields["held"] = strconv.FormatBool(t.Held)
	}
	reason := "pool " + string(t.Kind)
	if t.Todo != "" {
		fields["todo"] = t.Todo
		reason += " " + t.Todo
	}
	idleOrHeld := t.Kind == fleet.PoolIdle || t.Kind == fleet.PoolHeld
	var cause IdleCause
	if idleOrHeld {
		cause = p.idleCause(t)
		maps.Copy(fields, p.idleFields(cause))
	}
	if t.Kind == fleet.PoolIdle {
		p.Publish.emitIdle(CodePoolIdle, reason, fields, cause)
	} else {
		p.Publish.emit("Pool.Run", transitionCodes[t.Kind], signalcenter.SeverityInfo, reason, fields)
	}
	if t.Kind == fleet.PoolLaunched || t.Kind == fleet.PoolBackfilled {
		p.FamilyHolds.forget(t.Todo)
	}
	if t.Kind == fleet.PoolExited {
		p.Phases.delete(t.Todo)
	}
	if idleOrHeld && cause != CauseHostPressure && cause != CauseSystemHalt && cause != CauseDiskFloor && p.MinLanes > 0 && t.Live < p.MinLanes && (p.Halted == nil || !p.Halted()) {
		uFields := map[string]string{
			"live":      strconv.Itoa(t.Live),
			"target":    strconv.Itoa(t.Target),
			"min_lanes": strconv.Itoa(p.MinLanes),
			"ready":     strconv.Itoa(t.Pending),
		}
		if held := p.FamilyHolds.Summary(); held != "" {
			uFields["family_held"] = held
		}
		maps.Copy(uFields, p.idleFields(cause))
		uReason := fmt.Sprintf("pool underfilled: %d of %d lanes live, min_lanes %d", t.Live, t.Target, p.MinLanes)
		p.Publish.emitIdle(CodePoolUnderfilled, uReason, uFields, cause)
	}
	p.recordRotation(t)
}

func (p Pool) recover(lane Lane, ret Return) {
	if !ret.Stopped {
		return
	}
	if p.Reap != nil {
		p.Reap(lane)
	}
	if p.Locate != nil {
		p.check(lane.Key, "seal", p.seal(lane))
	}
	if p.Claims == nil {
		return
	}
	todo := lane.Key
	p.check(todo, "release", p.Claims.Release(todo, releaseReason))
	if ret.Stops >= 2 {
		p.check(todo, "park", p.Claims.Park(todo, ParkReason))
	}
}

func (p Pool) seal(lane Lane) error {
	cycle, ok := p.Locate(lane)
	if !ok {
		return errors.New("no cycle of the lane was found in the runs directory")
	}
	if p.Publish != nil {
		p.Publish(signalcenter.Event{Cycle: cycle, Module: signalcenter.ModuleLoop, Origin: "Pool.seal",
			Kind: signalcenter.KindCycleSealed, Severity: signalcenter.SeverityInfo,
			Reason: cyclestate.CycleTerminationLaneDeadline,
			Fields: map[string]string{cyclestate.SealedTerminationField: cyclestate.CycleTerminationLaneDeadline, "todo": lane.Key}})
	}
	return nil
}

func (p Pool) check(todo, step string, err error) {
	if err == nil {
		return
	}
	p.Publish.emit("Pool.recover", CodeLaneRecoveryFailed, signalcenter.SeverityWarn,
		"orchestrator: "+step+" of "+todo+" after its deadline stop failed: "+err.Error(),
		map[string]string{"todo": todo, "step": step, "error": err.Error()})
}

func RecordShadow(publish Publish) func(admission.ShadowAdmission) {
	var mu sync.Mutex
	seen := map[[2]string]bool{}
	return func(s admission.ShadowAdmission) {
		key := [2]string{s.ID, s.HeldBy}
		mu.Lock()
		fresh := !seen[key]
		seen[key] = true
		mu.Unlock()
		if !fresh {
			return
		}
		publish.emit("admission.Shadow", CodeAdmissionShadow, signalcenter.SeverityInfo,
			fmt.Sprintf("optimistic admission would admit %s beside %s (%s)", s.ID, s.HeldBy, s.Reason),
			map[string]string{"todo": s.ID, "held_by": s.HeldBy, "rank": strconv.Itoa(s.Rank), "cells": strings.Join(s.Cells, ","), "reason": s.Reason})
	}
}

func RecordRelease(publish Publish) func(admission.Release) {
	var mu sync.Mutex
	seen := map[[2]string]bool{}
	return func(r admission.Release) {
		key := [2]string{r.Holder, r.Todo}
		mu.Lock()
		fresh := !seen[key]
		seen[key] = true
		mu.Unlock()
		if !fresh {
			return
		}
		cell := strings.Join(r.Cells, ",")
		publish.emit("admission.Release", CodeCellReleased, signalcenter.SeverityInfo,
			fmt.Sprintf("ship-queued lane %s released cell %s and admitted %s", r.Holder, cell, r.Todo),
			map[string]string{"holder": r.Holder, "cell": cell, "todo": r.Todo})
	}
}

func AdmitByCell(a admission.Admitter) Admit {
	return AdmitByCellPhased(a, nil)
}

func AdmitByCellPhased(a admission.Admitter, phases *LanePhases) Admit {
	return func(inFlight, pending []fleet.Todo) int {
		holdings := make([]admission.Holding, len(inFlight))
		for i, td := range inFlight {
			phase, diff := phases.get(td.ID)
			holdings[i] = admission.Holding{Lane: td.ID, Todo: td, Phase: phase, FinalDiff: diff}
		}
		admitted, _ := a.Admit(holdings, pending, 1)
		if len(admitted) == 0 {
			return -1
		}
		return admitted[0].Rank
	}
}
