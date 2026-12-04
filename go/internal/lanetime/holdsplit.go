package lanetime

import (
	"strconv"
	"time"
)

const (
	CodeIdenticalRebaseShadow = "ORCHESTRATOR_IDENTICAL_REBASE_SHADOW"
	CodeShipLandStarted       = "SHIP_LAND_STARTED"
)

type HoldSplit struct {
	Holds    int     `json:"holds"`
	Known    int     `json:"known"`
	Unknown  int     `json:"unknown"`
	HoldS    float64 `json:"hold_s"`
	RebaseS  float64 `json:"rebase_s"`
	GatesS   float64 `json:"gates_s"`
	ShipTryS float64 `json:"ship_try_s"`
	LandS    float64 `json:"land_s"`
}

type holdSample struct {
	known                        bool
	hold, rebase, gates, shipTry time.Duration
	land                         time.Duration
}

type openHold struct {
	grant, decision, land time.Time
	gates                 time.Duration
	gatesUnreadable       bool
}

func (o *openHold) noteDecision(l signalLine) {
	if !o.decision.IsZero() {
		return
	}
	ms, err := strconv.ParseInt(l.Fields.RecheckMS, 10, 64)
	o.decision, o.gates, o.gatesUnreadable = l.TS, time.Duration(ms)*time.Millisecond, err != nil
}

func (o *openHold) noteLand(at time.Time) {
	if o.land.IsZero() {
		o.land = at
	}
}

func (o openHold) split(holdMS string) holdSample {
	ms, err := strconv.ParseInt(holdMS, 10, 64)
	if err != nil || o.decision.IsZero() || o.gatesUnreadable {
		return holdSample{}
	}
	hold := time.Duration(ms) * time.Millisecond
	end := o.grant.Add(hold)
	land := o.land
	if land.IsZero() {
		land = end
	}
	toDecision := o.decision.Sub(o.grant)
	s := holdSample{known: true, hold: hold, gates: min(o.gates, toDecision), shipTry: land.Sub(o.decision), land: end.Sub(land)}
	s.rebase = toDecision - s.gates
	if toDecision < 0 || s.shipTry < 0 || s.land < 0 {
		return holdSample{}
	}
	return s
}

func holdSplitOf(samples []holdSample) HoldSplit {
	var out HoldSplit
	for _, s := range samples {
		out.Holds++
		if !s.known {
			out.Unknown++
			continue
		}
		out.Known++
		out.HoldS += s.hold.Seconds()
		out.RebaseS += s.rebase.Seconds()
		out.GatesS += s.gates.Seconds()
		out.ShipTryS += s.shipTry.Seconds()
		out.LandS += s.land.Seconds()
	}
	return out
}
