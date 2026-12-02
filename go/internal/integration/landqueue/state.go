package landqueue

import (
	"fmt"
	"slices"
	"time"
)

const (
	RoleMain  = "main"
	RoleProbe = "probe"
	RoleRerun = "rerun"
	RoleBase  = "base"

	OutcomeOpen        = "open"
	OutcomeGreen       = "green"
	OutcomeRed         = "red"
	OutcomeMainRed     = "main_red"
	OutcomeHostFailure = "host_failure"
	OutcomeUnfinished  = "unfinished"
	OutcomeCarried     = "carried"

	ScoreCorrect       = "correct"
	ScoreFalseEjection = "false_ejection"
	ScoreEscape        = "escape"
	ScoreUnscored      = "unscored"
)

var (
	roles    = []string{RoleMain, RoleProbe, RoleRerun, RoleBase}
	outcomes = []string{OutcomeOpen, OutcomeGreen, OutcomeRed, OutcomeMainRed, OutcomeHostFailure, OutcomeUnfinished, OutcomeCarried}
	scores   = []string{ScoreCorrect, ScoreFalseEjection, ScoreEscape, ScoreUnscored}
)

type Verify struct {
	ID             string    `json:"id"`
	Role           string    `json:"role"`
	Base           string    `json:"base,omitempty"`
	Members        []int     `json:"members,omitempty"`
	Tip            string    `json:"tip,omitempty"`
	Tree           string    `json:"tree,omitempty"`
	Ref            string    `json:"ref,omitempty"`
	RunID          string    `json:"run_id,omitempty"`
	DeciderVersion string    `json:"decider_version,omitempty"`
	OpenedAt       time.Time `json:"opened_at"`
	StartedAt      time.Time `json:"started_at"`
	EndedAt        time.Time `json:"ended_at"`
	Outcome        string    `json:"outcome"`
	Promoted       bool      `json:"promoted,omitempty"`
	WindowBusyAt   time.Time `json:"window_busy_at"`
	Gates          []string  `json:"gates,omitempty"`
}

type Ejection struct {
	Member int    `json:"member"`
	Verify string `json:"verify"`
}

type State struct {
	Verifies   []Verify    `json:"verifies,omitempty"`
	Ejections  []Ejection  `json:"ejections,omitempty"`
	Streaks    map[int]int `json:"streaks,omitempty"`
	ShadowHead string      `json:"shadow_head,omitempty"`
}

func ValidScore(score string) bool {
	return score == "" || slices.Contains(scores, score)
}

func (s State) Validate(isMember func(cycle int) bool) error {
	ids := map[string]bool{}
	for _, v := range s.Verifies {
		if err := v.validate(isMember, ids); err != nil {
			return err
		}
		ids[v.ID] = true
	}
	for _, e := range s.Ejections {
		switch {
		case !isMember(e.Member):
			return fmt.Errorf("landqueue: ejection of member %d, who is not a member of the pool", e.Member)
		case !ids[e.Verify]:
			return fmt.Errorf("landqueue: ejection of member %d names verify %q, which the queue does not hold", e.Member, e.Verify)
		}
	}
	for member, streak := range s.Streaks {
		switch {
		case !isMember(member):
			return fmt.Errorf("landqueue: streak of member %d, who is not a member of the pool", member)
		case streak < 0:
			return fmt.Errorf("landqueue: streak of member %d is negative", member)
		}
	}
	return nil
}

func (v Verify) validate(isMember func(int) bool, seen map[string]bool) error {
	switch {
	case v.ID == "":
		return fmt.Errorf("landqueue: a verify has no id")
	case seen[v.ID]:
		return fmt.Errorf("landqueue: the queue repeats id %q", v.ID)
	case !slices.Contains(roles, v.Role):
		return fmt.Errorf("landqueue: verify %q has role %q", v.ID, v.Role)
	case !slices.Contains(outcomes, v.Outcome):
		return fmt.Errorf("landqueue: verify %q has outcome %q", v.ID, v.Outcome)
	case !v.StartedAt.IsZero() && !v.EndedAt.IsZero() && v.EndedAt.Before(v.StartedAt):
		return fmt.Errorf("landqueue: verify %q ends before it starts", v.ID)
	}
	for _, m := range v.Members {
		if !isMember(m) {
			return fmt.Errorf("landqueue: verify %q: member %d is not a member of the pool", v.ID, m)
		}
	}
	return nil
}
