package verifylock

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestObserverWaitEvent_TheWholeEventIsPinnedForEveryOutcomeAndForTokens(t *testing.T) {
	cases := []struct {
		name     string
		tokens   int
		err      error
		severity signalcenter.Severity
		reason   string
		fields   map[string]string
	}{
		{"acquired", 0, nil, signalcenter.SeverityInfo,
			"build-floor waited 1.5s at the host verification lock: acquired",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "acquired", "position": "2", "queue_len": "3"}},
		{"abandoned", 0, ErrAbandoned, signalcenter.SeverityWarn,
			"build-floor waited 1.5s at the host verification lock: abandoned",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "abandoned", "position": "2", "queue_len": "3"}},
		{"unserialized", 0, context.Canceled, signalcenter.SeverityWarn,
			"build-floor waited 1.5s at the host verification lock: unserialized",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "unserialized", "position": "2", "queue_len": "3"}},
		{"tokens", 4, errors.New("open failed"), signalcenter.SeverityWarn,
			"build-floor waited 1.5s at the host verification lock: unserialized",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "unserialized", "position": "2", "queue_len": "3", "tokens": "4"}},
	}
	for _, c := range cases {
		o := Observer{Source: "build-floor", Cycle: 9, RunID: "run-1", Tokens: c.tokens}
		got := o.waitEvent(1500*time.Millisecond, Standing{Position: 2, QueueLen: 3}, c.err)
		want := signalcenter.Event{
			Cycle: 9, RunID: "run-1", Module: signalcenter.ModuleHost, Origin: "verifylock.Observer", Kind: signalcenter.KindLoopWarning,
			Code: signalcenter.CodeHostVerifyLockWait, Severity: c.severity, Reason: c.reason, Fields: c.fields,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: event drifted\n got %+v\nwant %+v", c.name, got, want)
		}
	}
}
