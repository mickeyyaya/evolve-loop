package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestSignalsTail_AWaveFollowEndsWhenEveryLiveLaneHasSealed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	leaseRun(t, root, "cycle-5")
	leaseRun(t, root, "cycle-7")
	leaseRun(t, root, "scratch")
	strangerSealed := tailTestEvent(9, "2026-11-29T10:00:01Z", signalcenter.KindCycleSealed)
	fiveSealed := tailTestEvent(5, "2026-11-29T10:00:02Z", signalcenter.KindCycleSealed)
	sevenWorks := tailTestEvent(7, "2026-11-29T10:00:03Z", signalcenter.KindPhaseOutcome)
	sevenSealed := tailTestEvent(7, "2026-11-29T10:00:04Z", signalcenter.KindCycleSealed)
	src := newScriptedTailEvents(
		[]reader.Item{signalItem("signals", strangerSealed), signalItem("signals", fiveSealed)},
		[]reader.Item{signalItem("signals", sevenWorks)},
		[]reader.Item{signalItem("signals", sevenSealed)},
	)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(ctx, []string{"--follow"}, tailEnvOver(root, src, nil), &stdout, &stderr)

	want := tailTestLine(strangerSealed) + tailTestLine(fiveSealed) + tailTestLine(sevenWorks) + tailTestLine(sevenSealed)
	if rc != 0 || stdout.String() != want {
		t.Errorf("rc %d stdout %q stderr %q, want every record up to the seal of the last live lane:\n%s", rc, stdout.String(), stderr.String(), want)
	}
	if ctx.Err() != nil {
		t.Errorf("the follow ran until it was cancelled; want it to end on its own at the seal of lanes 5 and 7; the seal of cycle 9 holds no lease and ends nothing")
	}
	if strings.Count(stdout.String(), "\n") != 4 {
		t.Errorf("stdout %q, want 4 lines", stdout.String())
	}
}
