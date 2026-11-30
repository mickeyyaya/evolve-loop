package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

type feedWaiter struct {
	t        *testing.T
	armed    []wake.Targets
	armErr   error
	deadline []time.Time
	steps    []func(cancel context.CancelFunc) (wake.Wake, error)
	cancel   context.CancelFunc
}

func (w *feedWaiter) Arm(targets wake.Targets) error {
	w.armed = append(w.armed, targets)
	return w.armErr
}

func (w *feedWaiter) Wait(ctx context.Context, deadline time.Time) (wake.Wake, error) {
	w.deadline = append(w.deadline, deadline)
	if len(w.deadline) > len(w.steps) {
		w.t.Fatalf("the follow waited %d times; the script holds %d", len(w.deadline), len(w.steps))
	}
	return w.steps[len(w.deadline)-1](w.cancel)
}

func appendFeed(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

func feedLine(seq int, text string) string {
	return `{"seq":` + string(rune('0'+seq)) + `,"kind":"assistant_text","data":{"text":"` + text + `"}}`
}

func followOverFeed(t *testing.T, ws string, w *feedWaiter) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.t, w.cancel = t, cancel
	var stdout, stderr lockedBuffer
	rc := runBridgeWatchFollow(ctx, w, &stdout, &stderr, ws, "scout")
	return rc, stdout.String(), stderr.String()
}

func TestBridgeWatch_FollowWakesOnTheFeedWithoutATicker(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	appendFeed(t, feed, feedLine(1, "first"))
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		func(context.CancelFunc) (wake.Wake, error) {
			appendFeed(t, feed, feedLine(2, "second"))
			return wake.Wake{Changed: true}, nil
		},
		func(context.CancelFunc) (wake.Wake, error) { return wake.Wake{Changed: true}, nil },
		func(context.CancelFunc) (wake.Wake, error) {
			appendFeed(t, feed, feedLine(3, "third"), feedLine(4, "fourth"))
			return wake.Wake{Changed: true}, nil
		},
		func(cancel context.CancelFunc) (wake.Wake, error) {
			cancel()
			return wake.Wake{}, context.Canceled
		},
	}}

	rc, stdout, stderr := followOverFeed(t, ws, w)

	want := strings.Join([]string{
		"seq=2 assistant_text second",
		"seq=3 assistant_text third",
		"seq=4 assistant_text fourth",
	}, "\n") + "\n"
	if rc != 0 || stdout != want {
		t.Errorf("rc %d stdout:\n%s\nwant (each new line once, the line before the arm never):\n%s\nstderr %q", rc, stdout, want, stderr)
	}
	for i, deadline := range w.deadline {
		if !deadline.IsZero() {
			t.Errorf("wait %d has deadline %v, want none: the follow arms a kernel watch and no timer", i+1, deadline)
		}
	}
	if len(w.armed) != 1 {
		t.Fatalf("armed %d times, want once", len(w.armed))
	}
	armed := w.armed[0]
	if !slices.Contains(armed.Dirs, filepath.Dir(feed)) && !slices.Contains(armed.Files, feed) {
		t.Errorf("armed %+v, want the feed %s or its directory", armed, feed)
	}
}

func TestBridgeWatch_FollowOfAFeedThatAppearsLaterPrintsItFromTheStart(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		func(context.CancelFunc) (wake.Wake, error) {
			appendFeed(t, feed, feedLine(1, "born"))
			return wake.Wake{Changed: true}, nil
		},
		func(cancel context.CancelFunc) (wake.Wake, error) {
			cancel()
			return wake.Wake{}, context.Canceled
		},
	}}

	rc, stdout, stderr := followOverFeed(t, ws, w)

	if rc != 0 || stdout != "seq=1 assistant_text born\n" {
		t.Errorf("rc %d stdout %q stderr %q, want the first line of the new feed", rc, stdout, stderr)
	}
}

func TestBridgeWatch_FollowFailuresExitTwoAndNameTheCommand(t *testing.T) {
	t.Parallel()
	cases := map[string]*feedWaiter{
		"the arm fails":  {armErr: errors.New("no kernel wake")},
		"the wait fails": {steps: []func(context.CancelFunc) (wake.Wake, error){func(context.CancelFunc) (wake.Wake, error) { return wake.Wake{}, errors.New("kernel gone") }}},
	}
	for name, w := range cases {
		rc, stdout, stderr := followOverFeed(t, t.TempDir(), w)

		if rc != exitIO || stdout != "" || !strings.Contains(stderr, "evolve bridge watch:") {
			t.Errorf("%s: rc %d stdout %q stderr %q, want exit %d and a line that names the command", name, rc, stdout, stderr, exitIO)
		}
	}
}
