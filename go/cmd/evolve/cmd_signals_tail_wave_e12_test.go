package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func leaseRun(t *testing.T, root, dirName string) {
	t.Helper()
	dir := paths.EvolveDirOf(root) + "/runs/" + dirName
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runlease.Write(dir, runlease.Lease{OwnerPID: os.Getpid()}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestSignalsTail_WaveReadsEveryLiveRunInInstantOrderAndIgnoresLeasesOfNoCycle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	five := tailTestEvent(5, "2026-11-29T10:00:02Z", signalcenter.KindPhaseOutcome)
	seven := tailTestEvent(7, "2026-11-29T10:00:01Z", signalcenter.KindPhaseOutcome)
	appendTailEvents(t, root, 5, five)
	appendTailEvents(t, root, 7, seven)
	appendTailEvents(t, root, 6, tailTestEvent(6, "2026-11-29T10:00:00Z", signalcenter.KindPhaseOutcome))
	leaseRun(t, root, "cycle-7")
	leaseRun(t, root, "cycle-5")
	leaseRun(t, root, "scratch")
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), nil, tailEnv{ProjectRoot: root}, &stdout, &stderr)

	if want := tailTestLine(seven) + tailTestLine(five); rc != 0 || stdout.String() != want {
		t.Errorf("rc %d stdout %q stderr %q, want the live runs only:\n%s", rc, stdout.String(), stderr.String(), want)
	}
}

func TestSignalsTail_FollowWriteFailureExitsTwo(t *testing.T) {
	t.Parallel()
	sealed := tailTestEvent(3, "2026-11-29T10:00:03Z", signalcenter.KindCycleSealed)
	src := newScriptedTailEvents([]reader.Item{signalItem("signals", sealed)})
	var stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "3", "--follow"}, tailEnvOver(t.TempDir(), src, nil), failingTailWriter{}, &stderr)

	if rc != exitIO || !strings.Contains(stderr.String(), "write") {
		t.Errorf("rc %d stderr %q, want exit %d naming the write", rc, stderr.String(), exitIO)
	}
}

func TestSignalsTail_KernelEventsRefuseABrokenRouteAndANoKernelWake(t *testing.T) {
	t.Parallel()
	broken := testWatchEnv(&eventsTestWaiter{}, context.Background())
	broken.events = policy.EventsPolicy{Channels: []policy.EventChannel{{Name: "signals", Route: "kind=no.such"}}}
	noKernel := testWatchEnv(&eventsTestWaiter{}, context.Background())
	noKernel.waiter = func(*os.File) (reader.Waiter, error) { return nil, errors.New("no kernel wake") }
	for name, env := range map[string]eventsWatchEnv{"a broken route": broken, "no kernel wake": noKernel} {
		open := kernelTailEvents(tailOptions{follow: true}, env, &bytes.Buffer{}, &bytes.Buffer{})

		if src, err := open(t.TempDir()); err == nil || src != nil {
			t.Errorf("%s: source %v err %v, want an error and no source", name, src, err)
		}
	}
}
