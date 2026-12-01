// Package poolrotation decides whether the next pool may start while a closed pool still runs: the cause of a close, the first free slot after a close, and the five rules of the decision.
// See docs/architecture/packages/internal-poolrotation.md.
package poolrotation

type Close string

const (
	CloseNone         Close = ""
	CloseRunCap       Close = "run_cap"
	CloseOperatorStop Close = "operator_stop"
	CloseSystemHalt   Close = "system_halt"
	CloseDiskFloor    Close = "disk_floor"
)

const (
	KindLaunched   = "launched"
	KindBackfilled = "backfilled"
	KindIdle       = "idle"
	KindHeld       = "held"
	KindExited     = "exited"
	KindResupplied = "resupplied"
	KindFloorHold  = "floor_hold"
)

const (
	RuleStop                  = "stop"
	RuleNoFreeSlot            = "no_free_slot"
	RuleIntegrationNotEnforce = "integration_not_enforce"
	RuleFirstEnforcePool      = "first_enforce_pool"
	RuleRunCap                = "run_cap"
)

const IntegrationEnforce = "enforce"

type State struct {
	SystemHalt bool
	Held       bool
	Stopped    bool
	Capped     bool
}

func CloseOf(s State) Close {
	switch {
	case s.SystemHalt:
		return CloseSystemHalt
	case s.Held:
		return CloseDiskFloor
	case s.Stopped:
		return CloseOperatorStop
	case s.Capped:
		return CloseRunCap
	}
	return CloseNone
}

type Tracker struct{ closed bool }

func (t Tracker) Observe(kind string, c Close) (Tracker, bool) {
	switch kind {
	case KindLaunched, KindBackfilled:
		return Tracker{}, false
	case KindIdle, KindHeld:
		if c == CloseNone {
			return Tracker{}, false
		}
		return Tracker{closed: true}, !t.closed
	}
	return t, false
}

type Input struct {
	Close            Close
	Live             int
	Width            int
	Integration      string
	FirstEnforcePool bool
}

type Decision struct {
	Rotate bool
	Free   int
	Rule   string
}

func Decide(in Input) Decision {
	free := max(in.Width-in.Live, 0)
	switch {
	case in.Close != CloseRunCap:
		return Decision{Rule: RuleStop}
	case free == 0:
		return Decision{Rule: RuleNoFreeSlot}
	case in.Integration != IntegrationEnforce:
		return Decision{Rule: RuleIntegrationNotEnforce}
	case in.FirstEnforcePool:
		return Decision{Rule: RuleFirstEnforcePool}
	}
	return Decision{Rotate: true, Free: free, Rule: RuleRunCap}
}
