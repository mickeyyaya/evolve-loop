package landqueue

import (
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func inPool(members ...int) func(int) bool {
	return func(c int) bool {
		for _, m := range members {
			if m == c {
				return true
			}
		}
		return false
	}
}

func validState() State {
	return State{
		Verifies: []Verify{
			{ID: "b1", Role: RoleMain, Members: []int{4, 5}, OpenedAt: at, StartedAt: at.Add(time.Second), EndedAt: at.Add(time.Minute), Outcome: OutcomeRed},
			{ID: "b1-v2", Role: RoleRerun, Members: []int{4, 5}, OpenedAt: at, Outcome: OutcomeOpen},
		},
		Ejections:  []Ejection{{Member: 5, Verify: "b1"}},
		Streaks:    map[int]int{4: 0, 5: 3},
		ShadowHead: strings.Repeat("a", 40),
	}
}

func TestValidate_AWellFormedStateAndAnEmptyStateBothPass(t *testing.T) {
	t.Parallel()
	if err := validState().Validate(inPool(4, 5)); err != nil {
		t.Fatalf("valid state = %v", err)
	}
	if err := (State{}).Validate(inPool()); err != nil {
		t.Fatalf("empty state = %v", err)
	}
}

func TestValidate_RefusesEachSingleBrokenFieldOfAValidState(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mutate func(*State)
	}{
		{"unknown role", func(s *State) { s.Verifies[0].Role = "bogus" }},
		{"unknown outcome", func(s *State) { s.Verifies[0].Outcome = "bogus" }},
		{"no id", func(s *State) { s.Verifies[0].ID = "" }},
		{"repeated id", func(s *State) { s.Verifies[1].ID = "b1" }},
		{"member outside the pool", func(s *State) { s.Verifies[0].Members = []int{4, 9} }},
		{"ends before it starts", func(s *State) { s.Verifies[0].EndedAt = at }},
		{"ejected member outside the pool", func(s *State) { s.Ejections[0].Member = 9 }},
		{"ejection names no verify", func(s *State) { s.Ejections[0].Verify = "b9" }},
		{"streak of a stranger", func(s *State) { s.Streaks[9] = 1 }},
		{"negative streak", func(s *State) { s.Streaks[4] = -1 }},
	} {
		s := validState()
		if err := s.Validate(inPool(4, 5)); err != nil {
			t.Fatalf("%s: the control state is refused: %v", tc.name, err)
		}
		tc.mutate(&s)
		if err := s.Validate(inPool(4, 5)); err == nil {
			t.Errorf("%s: Validate passed a state with one broken field", tc.name)
		}
	}
}

func TestVocabulary_EachRoleOutcomeAndScoreIsADistinctWord(t *testing.T) {
	t.Parallel()
	for name, words := range map[string][]string{
		"role":    {RoleMain, RoleProbe, RoleRerun, RoleBase},
		"outcome": {OutcomeOpen, OutcomeGreen, OutcomeRed, OutcomeMainRed, OutcomeHostFailure, OutcomeUnfinished, OutcomeCarried},
		"score":   {ScoreCorrect, ScoreFalseEjection, ScoreEscape, ScoreUnscored},
	} {
		seen := map[string]bool{}
		for _, w := range words {
			if w == "" || seen[w] {
				t.Errorf("%s %q is empty or repeats", name, w)
			}
			seen[w] = true
		}
	}
	if !ValidScore(ScoreEscape) || !ValidScore("") || ValidScore("bogus") {
		t.Error("ValidScore does not accept each score and the empty score only")
	}
}
