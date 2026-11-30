package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

type secondArmFails struct{ feedWaiter }

func (w *secondArmFails) Arm(targets wake.Targets) error {
	w.armed = append(w.armed, targets)
	if len(w.armed) == 2 {
		return errors.New("kernel refused the feed")
	}
	return nil
}

func createFeedThenWake(t *testing.T, feed string) func(context.CancelFunc) (wake.Wake, error) {
	return func(context.CancelFunc) (wake.Wake, error) {
		appendFeed(t, feed, feedLine(1, "born"))
		return wake.Wake{Changed: true}, nil
	}
}

func TestBridgeWatch_FollowArmsTheFeedFileOnceTheFeedAppears(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		createFeedThenWake(t, feed),
		func(cancel context.CancelFunc) (wake.Wake, error) {
			cancel()
			return wake.Wake{}, context.Canceled
		},
	}}

	rc, _, _ := followOverFeed(t, ws, w)

	if rc != 0 || len(w.armed) != 2 {
		t.Fatalf("rc %d armed %d times, want 0 and a second arm once the feed exists", rc, len(w.armed))
	}
	if len(w.armed[0].Files) != 0 || !slices.Equal(w.armed[1].Files, []string{feed}) {
		t.Errorf("armed %+v, want no file before the feed exists and the feed file after", w.armed)
	}
}

func TestBridgeWatch_FollowArmsTheFeedFileAtOnceWhenTheFeedExists(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	appendFeed(t, feed, feedLine(1, "seed"))
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		func(cancel context.CancelFunc) (wake.Wake, error) {
			cancel()
			return wake.Wake{}, context.Canceled
		},
	}}

	followOverFeed(t, ws, w)

	if len(w.armed) != 1 || !slices.Equal(w.armed[0].Files, []string{feed}) {
		t.Errorf("armed %+v, want one arm holding the feed file, which an append wakes", w.armed)
	}
}

func TestBridgeWatch_FollowReportsAFailedArmOfTheFeedThatAppeared(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	w := &secondArmFails{feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		createFeedThenWake(t, feed),
	}}}
	w.feedWaiter.t = t

	var stdout, stderr lockedBuffer
	code := runBridgeWatchFollow(context.Background(), w, &stdout, &stderr, ws, "scout")

	if code != exitIO || !strings.Contains(stderr.String(), "kernel refused the feed") {
		t.Errorf("exit %d stderr %q, want exitIO naming the refused arm", code, stderr.String())
	}
}

func TestBridgeWatch_FollowReportsAFeedThatCannotBeRead(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.Mkdir(channel.FeedPath(ws, "scout"), 0o755); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr lockedBuffer
	code := runBridgeWatchFollow(context.Background(), &feedWaiter{t: t}, &stdout, &stderr, ws, "scout")

	if code != exitIO || !strings.Contains(stderr.String(), "evolve bridge watch:") {
		t.Errorf("exit %d stderr %q, want exitIO naming the command", code, stderr.String())
	}
}
