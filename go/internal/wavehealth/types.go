package wavehealth

import (
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchevents"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
)

type Outcome string

const (
	OutcomeContinue Outcome = "CONTINUE"
	OutcomeBrake    Outcome = "BRAKE"
	OutcomeFixLocal Outcome = "FIX-LOCAL"
)

type Result string

const (
	ResultOK       Result = "OK"
	ResultBrake    Result = "BRAKE"
	ResultFixLocal Result = "FIX-LOCAL"
	ResultHeld     Result = "HELD"
	ResultGap      Result = "GAP"
	ResultSkip     Result = "SKIP"
)

type Known[T any] struct {
	Value T
	Known bool
}

func Have[T any](v T) Known[T] { return Known[T]{Value: v, Known: true} }

type LoopState struct {
	Running   bool
	BrakeHeld bool
}

type SupplyFacts struct {
	Admissible int
	IdleCause  string
}

type WaveFacts struct {
	Start     time.Time
	Started   int
	Shipped   int
	PoolLive  Known[int]
	ShipTimes Known[[]time.Time]
	Supply    Known[SupplyFacts]
}

type DigestAt struct {
	Digest core.FailureDigest
	Class  string
	At     time.Time
}

type Failures struct {
	Digests []DigestAt
	Breaker core.BlockerBreakerConfig
}

type CycleEvent struct {
	Cycle int
	Event dispatchevents.Event
}

type StallLine struct {
	Lane      string
	At        time.Time
	LastEvent time.Time
}

func (l StallLine) Recovered() bool { return l.LastEvent.After(l.At) }

type LaneWait struct {
	Lane       string
	LastBeat   time.Time
	LastActive time.Time
	Beat       time.Duration
	Wait       time.Duration
	Position   int
	QueueLen   int
	OwnerPID   int
}

func (w LaneWait) Waiting(now time.Time) bool {
	return !w.LastBeat.IsZero() && w.LastBeat.After(w.LastActive) && now.Sub(w.LastBeat) < shipwindow.SilentAfterBeats*w.Beat
}

type CIState struct {
	Available  bool
	Local      bool
	Status     string
	Conclusion string
	RunID      string
}

func (c CIState) GreenLocalRecord() bool {
	return c.Local && c.Available && c.Status == "completed" && c.Conclusion == "success"
}

type LoadSample struct {
	At      time.Time
	PerCore float64
}

type Snapshot struct {
	Now         time.Time
	Settings    policy.WaveCheckinConfig
	Loop        Known[LoopState]
	Wave        Known[WaveFacts]
	Failures    Known[Failures]
	Abnormal    Known[[]CycleEvent]
	Stalls      Known[[]StallLine]
	Waits       Known[[]LaneWait]
	CI          Known[CIState]
	DiskFree    Known[uint64]
	LoadSamples Known[[]LoadSample]
}

type Step struct {
	ID        string `json:"id"`
	Reading   string `json:"reading"`
	Threshold string `json:"threshold"`
	Result    Result `json:"result"`
	Action    string `json:"action,omitempty"`
}

type Report struct {
	Steps   []Step  `json:"steps"`
	Outcome Outcome `json:"outcome"`
}
