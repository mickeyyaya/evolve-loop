package orchestrator

import (
	"strconv"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/poolrotation"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	CodeRotation           signalcenter.Code = "LOOP_ORCH_ROTATION"
	CodeRotationPortFailed signalcenter.Code = "LOOP_ORCH_ROTATION_PORT_FAILED"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleLoop, CodeRotation, "at the first free slot after a close of the pool, the decider of continuous admission (fleet.orchestrator.continuous, throughput T5a) recorded whether the next pool could start at once. Slices S1 to S3 only record, so applied is false and the pool drains as before; INFO. Fields: fields.pool, stage, applied, would_rotate, would_free, rule, cause, live_sum, width, integration, first_enforce_pool, deferred")
	signalcenter.RegisterCode(signalcenter.ModuleLoop, CodeRotationPortFailed, "a port that the rotation record reads failed at a close (the stage, the integration stage or the first enforce pool), so the pool wrote no rotation record and drained; WARN. Fields: fields.pool, port, error")
}

type RotationPorts struct {
	Stage        func() (string, error)
	Integration  func() (string, error)
	FirstEnforce func(pool int) (bool, error)
}

func (p Pool) recordRotation(t fleet.PoolTransition) {
	if p.Rotation == nil {
		return
	}
	closeCause := poolrotation.CloseOf(poolrotation.State{SystemHalt: p.systemHalted(), Held: t.Held, Stopped: t.Stopped, Capped: t.Capped})
	var fire bool
	*p.tracker, fire = p.tracker.Observe(string(t.Kind), closeCause)
	if !fire {
		return
	}
	stage, err := p.Rotation.Stage()
	if err != nil {
		p.rotationPortFailed("stage", err)
		return
	}
	if stage != StageShadow {
		return
	}
	integrationStage, err := p.Rotation.Integration()
	if err != nil {
		p.rotationPortFailed("integration", err)
		return
	}
	first, err := p.Rotation.FirstEnforce(p.ID)
	if err != nil {
		p.rotationPortFailed("first_enforce", err)
		return
	}
	d := poolrotation.Decide(poolrotation.Input{Close: closeCause, Live: t.Live, Width: t.Width, Integration: integrationStage, FirstEnforcePool: first})
	p.Publish.emit("Pool.Run", CodeRotation, signalcenter.SeverityInfo, "pool close "+string(closeCause)+": rule "+d.Rule, map[string]string{
		"pool": strconv.Itoa(p.ID), "stage": stage, "applied": "false",
		"would_rotate": strconv.FormatBool(d.Rotate), "would_free": strconv.Itoa(d.Free), "rule": d.Rule,
		"cause": string(closeCause), "live_sum": strconv.Itoa(t.Live), "width": strconv.Itoa(t.Width),
		"integration": integrationStage, "first_enforce_pool": strconv.FormatBool(first), "deferred": "",
	})
}

func (p Pool) rotationPortFailed(port string, err error) {
	p.Publish.emit("Pool.Run", CodeRotationPortFailed, signalcenter.SeverityWarn,
		"orchestrator: the "+port+" port of the rotation record failed, so the pool writes no record and drains: "+err.Error(),
		map[string]string{"pool": strconv.Itoa(p.ID), "port": port, "error": err.Error()})
}
