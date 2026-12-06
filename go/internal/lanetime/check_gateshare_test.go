package lanetime

import (
	"math"
	"strings"
	"testing"
	"time"
)

func gateShareWave(buildMin, modelMin, shipMin int, waits ...LockWait) WaveInput {
	start := at("10:00")
	buildEnd := start.Add(time.Duration(buildMin) * time.Minute)
	shipEnd := buildEnd.Add(time.Duration(shipMin) * time.Minute)
	spans := []Span{{Phase: "build", Start: start, End: buildEnd, Verdict: "PASS"}}
	if shipMin > 0 {
		spans = append(spans, Span{Phase: "ship", Start: buildEnd, End: shipEnd, Verdict: "PASS"})
	}
	var calls []Call
	if modelMin > 0 {
		calls = append(calls, Call{Phase: "build", Start: start, End: start.Add(time.Duration(modelMin) * time.Minute)})
	}
	return WaveInput{
		Number:  1,
		PID:     7,
		Start:   start,
		End:     at("14:00"),
		Samples: []Sample{{At: start, Live: 4, Target: 4, PID: 7}},
		Cycles:  []Cycle{{ID: 1, Spans: spans, Calls: calls, LockWaits: waits}},
	}
}

func TestCheck_GateShareExcludesShipTime(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		wave      WaveInput
		wantShare float64
		wantState string
	}{
		{
			name:      "model bound build with long ship",
			wave:      gateShareWave(60, 60, 40),
			wantShare: 0,
			wantState: StatusOK,
		},
		{
			name:      "low build host with long ship stays ok",
			wave:      gateShareWave(100, 90, 60),
			wantShare: 10.0 / 160.0,
			wantState: StatusOK,
		},
		{
			name:      "host bound build with ship breaches on build",
			wave:      gateShareWave(100, 30, 40),
			wantShare: 70.0 / 140.0,
			wantState: StatusBreach,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Check(tc.wave, checkBounds)
			if got.Status != tc.wantState {
				t.Errorf("status = %q, want %q (reasons=%v)", got.Status, tc.wantState, got.Reasons)
			}
			if math.Abs(got.GateShare-tc.wantShare) > 1e-9 {
				t.Errorf("gate_share = %v, want %v", got.GateShare, tc.wantShare)
			}
			if tc.wantState == StatusBreach {
				reason := strings.Join(got.Reasons, " ")
				if !strings.Contains(reason, "build phase") || strings.Contains(reason, "ship phase") {
					t.Errorf("breach reason = %q, want build phase without ship phase", reason)
				}
			}
		})
	}
}

func TestCheck_GateShareDoesNotDoubleCountLockWait(t *testing.T) {
	t.Parallel()
	t.Run("gate and seat waits subtracted once", func(t *testing.T) {
		t.Parallel()
		w := gateShareWave(100, 30, 0,
			LockWait{At: at("10:40"), Wait: 20 * time.Minute, Caller: CallerGate},
			LockWait{At: at("10:50"), Wait: 10 * time.Minute, Caller: "seat"},
		)
		got := Check(w, checkBounds)
		if got.Status != StatusBreach {
			t.Errorf("status = %q, want breach (40m net gate over 100m)", got.Status)
		}
		if math.Abs(got.GateShare-0.4) > 1e-9 {
			t.Errorf("gate_share = %v, want 0.4", got.GateShare)
		}
		if math.Abs(got.LockWaitShare-0.3) > 1e-9 {
			t.Errorf("lock_wait_share = %v, want 0.3", got.LockWaitShare)
		}
		if math.Abs(got.LockWaitGateShare-0.2) > 1e-9 {
			t.Errorf("lock_wait_gate_share = %v, want 0.2", got.LockWaitGateShare)
		}
	})

	t.Run("wait exceeding host time clamps to zero gate share", func(t *testing.T) {
		t.Parallel()
		w := gateShareWave(100, 30, 0,
			LockWait{At: at("10:40"), Wait: 90 * time.Minute, Caller: CallerGate},
		)
		got := Check(w, checkBounds)
		if got.Status != StatusOK {
			t.Errorf("status = %q, want ok when lock wait covers host time", got.Status)
		}
		if got.GateShare != 0 {
			t.Errorf("gate_share = %v, want 0", got.GateShare)
		}
		if math.Abs(got.LockWaitShare-0.7) > 1e-9 {
			t.Errorf("lock_wait_share = %v, want 0.7 (clamped to host)", got.LockWaitShare)
		}
	})
}

func TestCheck_GateShareZeroSpanGivesNoBreach(t *testing.T) {
	t.Parallel()
	t.Run("zero duration span with live samples", func(t *testing.T) {
		t.Parallel()
		w := gateShareWave(0, 0, 0)
		got := Check(w, checkBounds)
		if got.Status != StatusOK || got.GateShare != 0 || got.LockWaitShare != 0 || got.LockWaitGateShare != 0 {
			t.Errorf("got = %+v, want ok with zero shares", got)
		}
	})

	t.Run("no cycles with live samples", func(t *testing.T) {
		t.Parallel()
		w := WaveInput{
			Number:  2,
			PID:     7,
			Start:   at("10:00"),
			End:     at("14:00"),
			Samples: []Sample{{At: at("10:00"), Live: 4, Target: 4, PID: 7}},
		}
		got := Check(w, checkBounds)
		if got.Status != StatusOK || got.GateShare != 0 {
			t.Errorf("got = %+v, want ok with zero gate share", got)
		}
	})

	t.Run("zero duration span without live samples", func(t *testing.T) {
		t.Parallel()
		w := gateShareWave(0, 0, 0)
		w.Samples = nil
		got := Check(w, checkBounds)
		if got.Status != StatusLeftOut || got.GateShare != 0 {
			t.Errorf("got = %+v, want left_out with zero gate share", got)
		}
	})
}
