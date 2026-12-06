package orchestrator

import (
	"fmt"
	"maps"
	"strings"
	"sync"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type ReachHolders struct {
	mu        sync.Mutex
	held      map[string]admission.ShadowAdmission
	fileGrain map[string]admission.ShadowAdmission
}

func NewReachHolders() *ReachHolders {
	return &ReachHolders{
		held:      map[string]admission.ShadowAdmission{},
		fileGrain: map[string]admission.ShadowAdmission{},
	}
}

func (r *ReachHolders) Record(s admission.ShadowAdmission) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.held[s.ID] = s
	delete(r.fileGrain, s.ID)
}

func (r *ReachHolders) RecordFileGrain(s admission.ShadowAdmission) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fileGrain[s.ID] = s
}

func (r *ReachHolders) gate(next Admit) Admit {
	return func(inFlight, pending []fleet.Todo) int {
		r.mu.Lock()
		clear(r.held)
		clear(r.fileGrain)
		r.mu.Unlock()
		return next(inFlight, pending)
	}
}

func (r *ReachHolders) take(todo string) (admission.ShadowAdmission, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.held[todo]
	delete(r.held, todo)
	return s, ok
}

func (r *ReachHolders) takeAdmission(todo string) (s admission.ShadowAdmission, fileGrain, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok = r.held[todo]; ok {
		delete(r.held, todo)
		delete(r.fileGrain, todo)
		return s, false, true
	}
	if s, ok = r.fileGrain[todo]; ok {
		delete(r.fileGrain, todo)
		return s, true, true
	}
	return admission.ShadowAdmission{}, false, false
}

func (p Pool) carryReachHolder(td fleet.Todo, spec fleet.CycleSpec) fleet.CycleSpec {
	if p.Holders == nil {
		return spec
	}
	s, fileGrain, ok := p.Holders.takeAdmission(td.ID)
	if !ok {
		return spec
	}
	env := make(map[string]string, len(spec.Env)+1)
	maps.Copy(env, spec.Env)
	env[ipcenv.FleetReachHolderKey] = s.HeldBy
	spec.Env = env
	if fileGrain {
		p.Publish.emit("Pool.prepare", CodeAdmissionFileGrain, signalcenter.SeverityInfo,
			fmt.Sprintf("launched %s beside %s: admitted at file grain (%s)", td.ID, s.HeldBy, s.Reason),
			map[string]string{"todo": td.ID, "held_by": s.HeldBy, "cells": strings.Join(s.Cells, ","), "reason": s.Reason})
		return spec
	}
	p.Publish.emit("Pool.prepare", CodeAdmissionOptimistic, signalcenter.SeverityInfo,
		fmt.Sprintf("launched %s beside %s: only the optimistic rule admits it (%s)", td.ID, s.HeldBy, s.Reason),
		map[string]string{"todo": td.ID, "held_by": s.HeldBy, "reason": s.Reason})
	return spec
}

func RecordOptimisticFailure(todo, holder string, gateOf func(signalcenter.Event) (string, bool), publish Publish) signalcenter.Listener {
	var mu sync.Mutex
	var emittedEnv, emittedReal bool
	return func(e signalcenter.Event) {
		gate, failed := gateOf(e)
		if !failed {
			return
		}
		fields := map[string]string{"todo": todo, "held_by": holder, "gate": gate}
		gateClass := e.Fields["gate_class"]
		if gateClass != "" {
			fields["gate_class"] = gateClass
		}
		mu.Lock()
		emit := !emittedReal && (gateClass != "env" || !emittedEnv)
		if emit {
			if gateClass == "env" {
				emittedEnv = true
			} else {
				emittedReal = true
			}
		}
		mu.Unlock()
		if !emit {
			return
		}
		publish.emit("RecordOptimisticFailure", CodeOptimisticAdmissionFailed, signalcenter.SeverityWarn,
			fmt.Sprintf("lane %s, admitted beside %s only by the optimistic rule, failed %s", todo, holder, gate),
			fields)
	}
}
