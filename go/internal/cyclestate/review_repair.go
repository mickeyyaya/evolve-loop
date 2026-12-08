package cyclestate

type RoundSnapshot struct {
	Observed bool              `json:"observed,omitempty"`
	GapMass  float64           `json:"gap_mass"`
	Statuses map[string]string `json:"statuses,omitempty"`
}

type ReviewRepair struct {
	Rounds          []RoundSnapshot `json:"rounds,omitempty"`
	PendingFixRound int             `json:"pending_fix_round,omitempty"`
}

func (r *ReviewRepair) WithRound(round int, snapshot RoundSnapshot) *ReviewRepair {
	if round < 1 {
		return r
	}
	history := make([]RoundSnapshot, round-1, round)
	if r != nil {
		copy(history, r.Rounds)
	}
	return &ReviewRepair{Rounds: append(history, snapshot), PendingFixRound: r.Pending()}
}

func (r *ReviewRepair) WithPendingFixRound(round int) *ReviewRepair {
	if r == nil && round == 0 {
		return nil
	}
	return &ReviewRepair{Rounds: r.Snapshots(), PendingFixRound: round}
}

func (r *ReviewRepair) Pending() int {
	if r == nil {
		return 0
	}
	return r.PendingFixRound
}

func (r *ReviewRepair) Snapshots() []RoundSnapshot {
	if r == nil {
		return nil
	}
	return append([]RoundSnapshot(nil), r.Rounds...)
}
