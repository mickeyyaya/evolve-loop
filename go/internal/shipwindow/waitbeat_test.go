package shipwindow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type beatClock struct {
	mu sync.Mutex
	t  time.Time
}

func newBeatClock() *beatClock {
	return &beatClock{t: time.Date(2026, 12, 4, 2, 0, 0, 0, time.UTC)}
}

func (c *beatClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *beatClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

const (
	holderPID = 4100
	headPID   = 4101
	deadPID   = 4102
)

func writeHolder(t *testing.T, evolveDir string, heartbeat time.Time) {
	t.Helper()
	raw, err := json.Marshal(record{OwnerPID: holderPID, HeartbeatAt: heartbeat.UTC().Format(time.RFC3339Nano), Token: "holder"})
	if err != nil {
		t.Fatal(err)
	}
	staged := PathIn(evolveDir) + ".staged"
	if err := os.WriteFile(staged, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staged, PathIn(evolveDir)); err != nil {
		t.Fatal(err)
	}
}

func writeTicket(t *testing.T, evolveDir, name string) {
	t.Helper()
	dir := filepath.Join(evolveDir, queueDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func aliveExcept(dead ...int) func(int) bool {
	return func(pid int) bool {
		for _, d := range dead {
			if pid == d {
				return false
			}
		}
		return true
	}
}

type waiterRun struct {
	beats chan Waiting
	done  chan error
}

func startWaiter(t *testing.T, evolveDir string, clock *beatClock, alive func(int) bool) *waiterRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &waiterRun{beats: make(chan Waiting, 64), done: make(chan error, 1)}
	go func() {
		_, err := Acquire(ctx, evolveDir, Options{
			Now: clock.Now, Alive: alive, Poll: time.Millisecond, OwnerPID: 4200,
			OnWaiting: func(x Waiting) { w.beats <- x },
		})
		w.done <- err
	}()
	t.Cleanup(func() {
		cancel()
		<-w.done
	})
	waitForTicketOf(t, evolveDir, "-4200")
	return w
}

func waitForTicketOf(t *testing.T, evolveDir, suffix string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		matches, _ := filepath.Glob(filepath.Join(evolveDir, queueDirName, "*"+suffix))
		if len(matches) > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the waiter never enqueued a ticket ending %s", suffix)
}

func (w *waiterRun) next(t *testing.T) Waiting {
	t.Helper()
	select {
	case b := <-w.beats:
		return b
	case <-time.After(2 * time.Second):
		t.Fatal("no wait beat arrived")
		return Waiting{}
	}
}

func (w *waiterRun) expectSilence(t *testing.T) {
	t.Helper()
	select {
	case b := <-w.beats:
		t.Fatalf("unexpected wait beat %+v", b)
	case <-time.After(60 * time.Millisecond):
	}
}

func TestShipWindowLease_AWaiterBeatsEachFiveMinutesWhileALiveHolderHoldsTheWindow(t *testing.T) {
	dir := t.TempDir()
	clock := newBeatClock()
	writeHolder(t, dir, clock.Now())
	w := startWaiter(t, dir, clock, aliveExcept())

	clock.Advance(4 * time.Minute)
	writeHolder(t, dir, clock.Now())
	w.expectSilence(t)

	clock.Advance(time.Minute)
	writeHolder(t, dir, clock.Now())
	first := w.next(t)
	if first.Wait != 5*time.Minute || first.Beat != DefaultWaitBeat || first.OwnerPID != holderPID || first.Position != 1 || first.QueueLen != 1 {
		t.Fatalf("first beat = %+v, want wait 5m, beat 5m, owner %d, position 1 of 1", first, holderPID)
	}
	w.expectSilence(t)

	clock.Advance(5 * time.Minute)
	writeHolder(t, dir, clock.Now())
	if second := w.next(t); second.Wait != 10*time.Minute {
		t.Fatalf("second beat wait = %v, want 10m", second.Wait)
	}
}

func TestShipWindowLease_AWaiterBehindTheHeadBeatsWhileALiveHolderHoldsTheWindow(t *testing.T) {
	dir := t.TempDir()
	clock := newBeatClock()
	writeHolder(t, dir, clock.Now())
	writeTicket(t, dir, "00000000000000000001-000000001-4101")
	w := startWaiter(t, dir, clock, aliveExcept())

	clock.Advance(DefaultWaitBeat)
	writeHolder(t, dir, clock.Now())
	if b := w.next(t); b.Position != 2 || b.QueueLen != 2 {
		t.Fatalf("beat = %+v, want position 2 of 2 behind the head ticket", b)
	}
}

func TestShipWindowLease_AWaiterStaysSilentWhileNoLiveHolderHoldsTheWindow(t *testing.T) {
	dir := t.TempDir()
	clock := newBeatClock()
	writeTicket(t, dir, "00000000000000000001-000000001-4101")
	w := startWaiter(t, dir, clock, aliveExcept())

	clock.Advance(20 * time.Minute)
	w.expectSilence(t)

	writeHolder(t, dir, clock.Now().Add(-20*time.Minute))
	clock.Advance(DefaultWaitBeat)
	w.expectSilence(t)
}

func TestShipWindowLease_ABeatDueDuringAHandOffIsEmittedAtTheFirstPollWithALiveHolder(t *testing.T) {
	dir := t.TempDir()
	clock := newBeatClock()
	writeTicket(t, dir, "00000000000000000001-000000001-4101")
	w := startWaiter(t, dir, clock, aliveExcept())

	clock.Advance(DefaultWaitBeat + time.Second)
	w.expectSilence(t)

	writeHolder(t, dir, clock.Now())
	if b := w.next(t); b.Wait != DefaultWaitBeat+time.Second {
		t.Fatalf("beat wait = %v, want the beat that fell due during the hand-off", b.Wait)
	}
}

func TestShipWindowLease_ABeatReadsTheQueueAndRemovesNoTicket(t *testing.T) {
	dir := t.TempDir()
	clock := newBeatClock()
	writeHolder(t, dir, clock.Now())
	deadTicket := "99999999999999999999-000000001-4102"
	writeTicket(t, dir, "00000000000000000001-000000001-4101")
	w := startWaiter(t, dir, clock, aliveExcept(deadPID))
	writeTicket(t, dir, deadTicket)

	clock.Advance(DefaultWaitBeat)
	writeHolder(t, dir, clock.Now())
	if b := w.next(t); b.QueueLen != 2 {
		t.Fatalf("queue length = %d, want 2: the dead ticket is not counted", b.QueueLen)
	}
	if _, err := os.Stat(filepath.Join(dir, queueDirName, deadTicket)); err != nil {
		t.Fatalf("the beat removed a ticket: %v", err)
	}
}

func TestWaitBeat_AnUnreadableLeaseRecordGivesNoBeat(t *testing.T) {
	dir := t.TempDir()
	clock := newBeatClock()
	if err := os.Mkdir(PathIn(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	var beats int
	o := Options{Now: clock.Now, Alive: aliveExcept(), OnWaiting: func(Waiting) { beats++ }}.normalized()
	wb := newWaitBeat(dir, filepath.Join(dir, queueDirName), "t", clock.Now(), o)
	clock.Advance(DefaultWaitBeat)
	wb.tick()
	if beats != 0 {
		t.Fatalf("beats = %d, want 0 for an unreadable lease", beats)
	}
}

func TestQueueStanding_AMissingQueueReportsNoPosition(t *testing.T) {
	position, queueLen := queueStanding(filepath.Join(t.TempDir(), "absent"), "t", aliveExcept())
	if position != 0 || queueLen != 0 {
		t.Fatalf("standing = %d of %d, want 0 of 0", position, queueLen)
	}
}

func TestOptions_TheDefaultWaitBeatIsFiveMinutes(t *testing.T) {
	if got := (Options{}).normalized().WaitBeat; got != 5*time.Minute {
		t.Fatalf("WaitBeat = %v, want 5m", got)
	}
	if got := (Options{WaitBeat: time.Minute}).normalized().WaitBeat; got != time.Minute {
		t.Fatalf("WaitBeat = %v, want the explicit 1m", got)
	}
}

func TestLiveHolder_ReturnsTheRecordItTested(t *testing.T) {
	clock := newBeatClock()
	o := Options{Now: clock.Now, Alive: aliveExcept(deadPID)}.normalized()
	for name, tc := range map[string]struct {
		prepare     func(dir string)
		wantPresent bool
		wantLive    bool
		wantPID     int
	}{
		"no record":      {prepare: func(string) {}},
		"a fresh record": {prepare: func(dir string) { writeHolder(t, dir, clock.Now()) }, wantPresent: true, wantLive: true, wantPID: holderPID},
		"an expired record": {
			prepare:     func(dir string) { writeHolder(t, dir, clock.Now().Add(-DefaultTTL-time.Second)) },
			wantPresent: true, wantPID: holderPID,
		},
		"a corrupt record": {
			prepare:     func(dir string) { _ = os.WriteFile(PathIn(dir), []byte("{"), 0o644) },
			wantPresent: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			tc.prepare(dir)
			h, err := liveHolder(PathIn(dir), o)
			if err != nil {
				t.Fatal(err)
			}
			if h.present != tc.wantPresent || h.live != tc.wantLive || h.rec.OwnerPID != tc.wantPID {
				t.Fatalf("holder = %+v, want present=%v live=%v pid=%d", h, tc.wantPresent, tc.wantLive, tc.wantPID)
			}
		})
	}
}

func TestLiveHolder_AnUnreadableRecordIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(PathIn(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := liveHolder(PathIn(dir), Options{}.normalized()); err == nil {
		t.Fatal("want a read error")
	}
}

func TestTicketLive_OnlyATicketWithADeadOwnerIsDropped(t *testing.T) {
	alive := aliveExcept(deadPID)
	for name, tc := range map[string]struct {
		ticket string
		want   bool
	}{
		"a live owner":            {ticket: "00000000000000000001-000000001-4101", want: true},
		"a dead owner":            {ticket: "00000000000000000001-000000001-4102", want: false},
		"a name with no pid":      {ticket: "nopid", want: true},
		"a name with a bad pid":   {ticket: "00000000000000000001-000000001-x", want: true},
		"a name with a zero pid":  {ticket: "00000000000000000001-000000001-0", want: true},
		"a dead owner, any count": {ticket: "9-9-4102", want: false},
	} {
		if got := ticketLive(tc.ticket, alive); got != tc.want {
			t.Errorf("%s: ticketLive(%q) = %v, want %v", name, tc.ticket, got, tc.want)
		}
	}
}

func TestQueueHead_RemovesADeadTicketAndNamesTheLiveHead(t *testing.T) {
	dir := t.TempDir()
	dead, live, own := "00000000000000000001-000000001-4102", "00000000000000000002-000000001-4101", "00000000000000000003-000000001-4101"
	for _, name := range []string{dead, live, own} {
		writeTicket(t, dir, name)
	}
	queueDir := filepath.Join(dir, queueDirName)

	head, err := queueHead(queueDir, own, aliveExcept(deadPID))

	if err != nil || head != live {
		t.Fatalf("head = %q (%v), want the live ticket %q", head, err, live)
	}
	if _, statErr := os.Stat(filepath.Join(queueDir, dead)); !os.IsNotExist(statErr) {
		t.Fatalf("the acquire path left the dead ticket in place: %v", statErr)
	}
}

func TestQueueHead_AQueueDirectoryThatCannotBeReadIsAnError(t *testing.T) {
	_, err := queueHead(filepath.Join(t.TempDir(), "no-such-queue"), "own", aliveExcept(deadPID))

	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want the wrapped read error of the missing queue directory", err)
	}
}

func TestQueueHead_AnOwnTicketMissingFromTheQueueIsAnError(t *testing.T) {
	dir := t.TempDir()
	writeTicket(t, dir, "00000000000000000002-000000001-4102")

	if _, err := queueHead(filepath.Join(dir, queueDirName), "absent", aliveExcept(deadPID)); err == nil {
		t.Fatal("want an error for a queue without the own ticket")
	}
}

func TestSilentAfterBeats_IsTwoBeats(t *testing.T) {
	if SilentAfterBeats != 2 {
		t.Fatalf("SilentAfterBeats = %d, want 2: one missed beat is allowed, two make a lane silent", SilentAfterBeats)
	}
}

func TestWaiting_FieldsNameTheWaitAndTheOwner(t *testing.T) {
	got := Waiting{Wait: 90 * time.Second, Beat: time.Minute, OwnerPID: 7, OwnerHeartbeatAt: "h"}.Fields("ship")
	want := map[string]string{"holder": "ship", "wait_ms": "90000", "beat_ms": "60000", "owner_pid": "7", "owner_heartbeat_at": "h"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %s = %q, want %q", k, got[k], v)
		}
	}
}
