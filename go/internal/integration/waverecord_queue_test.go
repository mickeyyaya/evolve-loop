package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration/landqueue"
)

func TestWaveRecord_HoldsVerifyOnlyWhenTheQueueHoldsAVerify(t *testing.T) {
	t.Parallel()
	withVerify := validWaveRecord()
	withVerify.Queue = &landqueue.State{Verifies: []landqueue.Verify{{ID: "b1"}}}
	withEmptyQueue := validWaveRecord()
	withEmptyQueue.Queue = &landqueue.State{}
	cases := map[string]struct {
		rec  WaveRecord
		want bool
	}{
		"no queue":        {validWaveRecord(), false},
		"queue no verify": {withEmptyQueue, false},
		"queue a verify":  {withVerify, true},
	}
	for name, c := range cases {
		if got := c.rec.HoldsVerify(); got != c.want {
			t.Errorf("%s: HoldsVerify = %v, want %v", name, got, c.want)
		}
	}
}

func TestWaveRecord_ARecordWithNoQueueWritesNoQueueKey(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(validWaveRecord())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "queue") || strings.Contains(string(raw), "score") {
		t.Fatalf("a record with no queue changed its bytes: %s", raw)
	}
}

func TestWaveRecord_TheQueueAndTheScoreRoundTripAndValidate(t *testing.T) {
	t.Parallel()
	r := validWaveRecord()
	r.Queue = &landqueue.State{
		Verifies:  []landqueue.Verify{{ID: "b1", Role: landqueue.RoleMain, Members: []int{42}, Outcome: landqueue.OutcomeGreen}},
		Ejections: []landqueue.Ejection{{Member: 43, Verify: "b1"}},
	}
	m := r.Members[42]
	m.Score = landqueue.ScoreCorrect
	r.Members[42] = m
	if err := r.Validate(); err != nil {
		t.Fatalf("Validate = %v", err)
	}
	path, err := WriteWaveRecord(t.TempDir(), r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadWaveRecord(path)
	if err != nil || got.Queue == nil || len(got.Queue.Verifies) != 1 || got.Members[42].Score != landqueue.ScoreCorrect {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
}

func TestWaveRecord_ValidateRefusesABrokenQueueOrScore(t *testing.T) {
	t.Parallel()
	queueOf := func(v landqueue.Verify) func(*WaveRecord) {
		return func(r *WaveRecord) { r.Queue = &landqueue.State{Verifies: []landqueue.Verify{v}} }
	}
	good := landqueue.Verify{ID: "b1", Role: landqueue.RoleMain, Members: []int{42}, Outcome: landqueue.OutcomeOpen}
	withRole, withMember := good, good
	withRole.Role = "bogus"
	withMember.Members = []int{99}
	for _, tc := range []struct {
		name   string
		mutate func(*WaveRecord)
	}{
		{"unknown role", queueOf(withRole)},
		{"verify member outside the pool", queueOf(withMember)},
		{"unknown score", func(r *WaveRecord) {
			m := r.Members[42]
			m.Score = "bogus"
			r.Members[42] = m
		}},
	} {
		control := validWaveRecord()
		queueOf(good)(&control)
		if err := control.Validate(); err != nil {
			t.Fatalf("%s: the control record is refused: %v", tc.name, err)
		}
		r := validWaveRecord()
		r.Members = map[int]MemberState{42: r.Members[42], 43: r.Members[43], 44: r.Members[44]}
		tc.mutate(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s: Validate passed a record with one broken field", tc.name)
		}
	}
}
