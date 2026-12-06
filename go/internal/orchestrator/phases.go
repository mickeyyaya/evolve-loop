package orchestrator

import (
	"slices"
	"sync"
)

type lanePhase struct {
	phase     string
	finalDiff []string
}

type LanePhases struct {
	mu     sync.Mutex
	lanes  map[string]lanePhase
	intake *Intake
}

func NewLanePhases() *LanePhases {
	return &LanePhases{lanes: map[string]lanePhase{}}
}

func (p *LanePhases) bind(in *Intake) {
	p.mu.Lock()
	p.intake = in
	p.mu.Unlock()
}

func (p *LanePhases) Set(lane, phase string, finalDiff []string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.lanes[lane] = lanePhase{phase: phase, finalDiff: slices.Clone(finalDiff)}
	in := p.intake
	p.mu.Unlock()
	if in != nil {
		in.Kick()
	}
}

func (p *LanePhases) delete(lane string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	delete(p.lanes, lane)
	p.mu.Unlock()
}

func (p *LanePhases) get(lane string) (string, []string) {
	if p == nil {
		return "", nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	lp := p.lanes[lane]
	return lp.phase, slices.Clone(lp.finalDiff)
}

func (p *LanePhases) isPhase(lane, phase string) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lanes[lane].phase == phase
}
