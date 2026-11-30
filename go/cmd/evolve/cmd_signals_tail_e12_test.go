package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type scriptedTailEvents struct {
	mu        sync.Mutex
	batches   [][]reader.Item
	failWith  error
	deadlines []time.Time
	blocked   chan struct{}
	once      sync.Once
}

func newScriptedTailEvents(batches ...[]reader.Item) *scriptedTailEvents {
	return &scriptedTailEvents{batches: batches, blocked: make(chan struct{})}
}

func (s *scriptedTailEvents) Next(ctx context.Context, deadline time.Time) ([]reader.Item, error) {
	s.mu.Lock()
	s.deadlines = append(s.deadlines, deadline)
	if s.failWith != nil {
		s.mu.Unlock()
		return nil, s.failWith
	}
	if len(s.batches) > 0 {
		batch := s.batches[0]
		s.batches = s.batches[1:]
		s.mu.Unlock()
		return batch, nil
	}
	s.mu.Unlock()
	s.once.Do(func() { close(s.blocked) })
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s *scriptedTailEvents) seenDeadlines() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Time(nil), s.deadlines...)
}

func signalItem(channelName string, e signalcenter.Event) reader.Item {
	return reader.Item{Channel: channelName, Record: channel.Record{Source: "fixture", Signal: &e}}
}

func tailEnvOver(root string, src eventSource, openedDir *string) tailEnv {
	return tailEnv{ProjectRoot: root, OpenEvents: func(evolveDir string) (eventSource, error) {
		if openedDir != nil {
			*openedDir = evolveDir
		}
		return src, nil
	}}
}

type notifyingBuffer struct {
	lockedBuffer
	first chan struct{}
	once  sync.Once
}

func newNotifyingBuffer() *notifyingBuffer { return &notifyingBuffer{first: make(chan struct{})} }

func (n *notifyingBuffer) Write(p []byte) (int, error) {
	written, err := n.lockedBuffer.Write(p)
	n.once.Do(func() { close(n.first) })
	return written, err
}

func TestSignalsTail_FollowIsAViewOverTheSignalsChannel(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dispatched := tailTestEvent(3, "2026-11-29T10:00:01Z", signalcenter.KindPhaseDispatched)
	otherCycle := tailTestEvent(4, "2026-11-29T10:00:02Z", signalcenter.KindPhaseOutcome)
	sealed := tailTestEvent(3, "2026-11-29T10:00:03Z", signalcenter.KindCycleSealed)
	src := newScriptedTailEvents(
		[]reader.Item{signalItem("signals", dispatched), signalItem("signals", otherCycle)},
		[]reader.Item{signalItem("signals", sealed)},
	)
	var opened string
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "3", "--follow"}, tailEnvOver(root, src, &opened), &stdout, &stderr)

	want := tailTestLine(dispatched) + tailTestLine(sealed)
	if rc != 0 || stdout.String() != want {
		t.Errorf("rc %d stdout %q stderr %q, want only cycle 3 up to its seal:\n%s", rc, stdout.String(), stderr.String(), want)
	}
	if opened != paths.EvolveDirOf(root) {
		t.Errorf("opened %q, want the evolve dir %q", opened, paths.EvolveDirOf(root))
	}
	for i, deadline := range src.seenDeadlines() {
		if !deadline.IsZero() {
			t.Errorf("wait %d has deadline %v, want none: a follow arms a kernel watch and no timer", i, deadline)
		}
	}
	if _, err := os.Stat(paths.RunWorkspace(root, 3)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the per-cycle stream was read or made (%v), want the channel only", err)
	}
}

func TestSignalsTail_FollowOfAChannelArmsNoTimer(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reading := tailTestEvent(0, "2026-11-29T10:00:01Z", signalcenter.KindQualityReading)
	src := newScriptedTailEvents([]reader.Item{signalItem("quality.reading", reading)})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out := newNotifyingBuffer()
	done := make(chan int)
	go func() {
		done <- runSignalsTail(ctx, []string{"--channel", "quality.reading", "--follow"}, tailEnvOver(root, src, nil), out, &bytes.Buffer{})
	}()

	var rc int
	select {
	case <-src.blocked:
		cancel()
		rc = <-done
	case rc = <-done:
	}

	if rc != 0 || out.String() != tailTestLine(reading) {
		t.Errorf("rc %d stdout %q, want the reading once and exit 0 on cancel", rc, out.String())
	}
	for i, deadline := range src.seenDeadlines() {
		if !deadline.IsZero() {
			t.Errorf("wait %d has deadline %v, want none", i, deadline)
		}
	}
}

func TestSignalsTail_FollowOnAnEmptyChannelPrintsNothingAndEndsOnCancel(t *testing.T) {
	t.Parallel()
	src := newScriptedTailEvents()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var stdout bytes.Buffer
	done := make(chan int)
	go func() {
		done <- runSignalsTail(ctx, []string{"--follow"}, tailEnvOver(t.TempDir(), src, nil), &stdout, &bytes.Buffer{})
	}()

	var rc int
	select {
	case <-src.blocked:
		cancel()
		rc = <-done
	case rc = <-done:
	}

	if rc != 0 || stdout.Len() != 0 || len(src.seenDeadlines()) != 1 {
		t.Errorf("rc %d stdout %q waits %d, want exit 0, no output and one wait", rc, stdout.String(), len(src.seenDeadlines()))
	}
}

func TestSignalsTail_FollowNamesAGapOnStderrAndPrintsItNowhereElse(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sealed := tailTestEvent(3, "2026-11-29T10:00:03Z", signalcenter.KindCycleSealed)
	gap := reader.Item{Channel: "signals", Record: channel.Record{Source: "loop", Gap: &channel.Gap{Reason: channel.ReasonQueueFull, FirstSeq: 4, LastSeq: 6, From: 1, To: 2}}}
	src := newScriptedTailEvents([]reader.Item{gap, signalItem("signals", sealed)})
	var stdout, stderr bytes.Buffer

	rc := runSignalsTail(context.Background(), []string{"--cycle", "3", "--follow"}, tailEnvOver(root, src, nil), &stdout, &stderr)

	if rc != 0 || stdout.String() != tailTestLine(sealed) {
		t.Errorf("rc %d stdout %q, want only the seal", rc, stdout.String())
	}
	if !strings.Contains(stderr.String(), channel.ReasonQueueFull) || !strings.Contains(stderr.String(), "signals") {
		t.Errorf("stderr %q, want the gap and its channel named", stderr.String())
	}
}

func TestSignalsTail_FollowFailuresExitTwo(t *testing.T) {
	t.Parallel()
	cases := map[string]tailEnv{
		"the events cannot be opened": {OpenEvents: func(string) (eventSource, error) { return nil, errors.New("no kernel wake") }},
		"the wait fails": {OpenEvents: func(string) (eventSource, error) {
			return &scriptedTailEvents{failWith: errors.New("kernel gone")}, nil
		}},
	}
	for name, env := range cases {
		env.ProjectRoot = t.TempDir()
		var stdout, stderr bytes.Buffer

		rc := runSignalsTail(context.Background(), []string{"--follow"}, env, &stdout, &stderr)

		if rc != exitIO || stdout.Len() != 0 || !strings.Contains(stderr.String(), "signals tail") {
			t.Errorf("%s: rc %d stdout %q stderr %q, want exit %d, no output and a named error", name, rc, stdout.String(), stderr.String(), exitIO)
		}
	}
}

func TestSignalsTail_FollowANewArmReplaysNothingAndNeverPrintsARecordTwice(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	old := tailTestEvent(5, "2026-11-29T09:00:00Z", signalcenter.KindPhaseOutcome)
	old.Reason = "old-record"
	appendChannel(t, root, "signals", channel.Record{Source: "fixture", Signal: &old})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out := newNotifyingBuffer()
	done := make(chan int)
	go func() {
		done <- runSignalsTail(ctx, []string{"--follow"}, tailEnv{ProjectRoot: root}, out, &bytes.Buffer{})
	}()
	base := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	var probes []signalcenter.Event
	var rc int
feed:
	for i := 0; ; i++ {
		select {
		case <-out.first:
			cancel()
			rc = <-done
			break feed
		case rc = <-done:
			break feed
		case <-ctx.Done():
			rc = <-done
			break feed
		default:
		}
		probe := tailTestEvent(5, base.Add(time.Duration(i)*time.Second).Format(time.RFC3339), signalcenter.KindPhaseOutcome)
		probe.Reason = fmt.Sprintf("probe-%d", i)
		probes = append(probes, probe)
		appendChannel(t, root, "signals", channel.Record{Source: "fixture", Signal: &probe})
		runtime.Gosched()
	}

	printed := out.String()
	if rc != 0 || strings.Contains(printed, "old-record") {
		t.Errorf("rc %d output %q, want exit 0 and nothing from before the arm", rc, printed)
	}
	seen := 0
	for _, probe := range probes {
		switch n := strings.Count(printed, tailTestLine(probe)); {
		case n > 1:
			t.Errorf("probe %q printed %d times, want at most once", probe.Reason, n)
		case n == 1:
			seen++
		}
	}
	if seen == 0 {
		t.Errorf("output %q holds no record appended after the arm", printed)
	}
}

func TestSignalsTail_FollowThroughTheCommandReadsTheRealSignalsChannelUpToTheSeal(t *testing.T) {
	root := t.TempDir()
	t.Setenv("EVOLVE_PROJECT_ROOT", root)
	dispatched := tailTestEvent(3, "2026-11-29T10:00:01Z", signalcenter.KindPhaseDispatched)
	otherCycle := tailTestEvent(4, "2026-11-29T10:00:02Z", signalcenter.KindPhaseOutcome)
	sealed := tailTestEvent(3, "2026-11-29T10:00:03Z", signalcenter.KindCycleSealed)
	appendChannel(t, root, "signals",
		channel.Record{Source: "fixture", Signal: &dispatched},
		channel.Record{Source: "fixture", Signal: &otherCycle},
		channel.Record{Source: "fixture", Signal: &sealed})
	var stdout, stderr bytes.Buffer

	rc := runSignals([]string{"tail", "--cycle", "3", "--follow"}, nil, &stdout, &stderr)

	want := tailTestLine(dispatched) + tailTestLine(sealed)
	if rc != 0 || stdout.String() != want {
		t.Errorf("rc %d stdout %q stderr %q, want:\n%s", rc, stdout.String(), stderr.String(), want)
	}
	if _, err := os.Stat(paths.RunWorkspace(root, 3)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the per-cycle stream was read or made (%v), want the channel only", err)
	}
}
