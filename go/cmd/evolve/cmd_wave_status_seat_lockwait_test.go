package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

const (
	lockWaitPane = "agy> run the verification\n" +
		"[verify] single-flight: waiting 42s for the host verification lock (another process holds it), queue position 2 of 3, holder pid 4242 — /tmp/verify.lock\n"
	idlePane          = "agy> \n"
	unrelatedWaitPane = "agy> waiting for your answer on the plan\nthe verification finished\n"
)

type paneCapture struct {
	calls []string
	text  string
	err   error
}

func (c *paneCapture) fn(_ context.Context, socket, session string) (string, error) {
	c.calls = append(c.calls, socket+"/"+session)
	return c.text, c.err
}

type lockWaitRig struct {
	*seatRig
	capture *paneCapture
}

func (r *lockWaitRig) harness() *waveHarness {
	h := newWaveHarness()
	d := r.deps()
	d.capturePane = r.capture.fn
	h.seatDeps = &d
	return h
}

func (r *lockWaitRig) statusJSON(t *testing.T) []seatRowJSON {
	t.Helper()
	h := r.harness()
	if rc := h.run("status", "--json", "--project-root", r.plane.root); rc != 0 {
		t.Fatalf("wave status exit %d; stderr=%s", rc, h.stderr.String())
	}
	var out struct {
		Seats []seatRowJSON `json:"seats"`
	}
	if err := json.Unmarshal(h.stdout.Bytes(), &out); err != nil {
		t.Fatalf("wave status --json is not JSON: %v\n%s", err, h.stdout.String())
	}
	return out.Seats
}

func (r *lockWaitRig) statusText(t *testing.T) string {
	t.Helper()
	h := r.harness()
	if rc := h.run("status", "--project-root", r.plane.root); rc != 0 {
		t.Fatalf("wave status exit %d; stderr=%s", rc, h.stderr.String())
	}
	return h.stdout.String()
}

func lockWaitSeatRig(t *testing.T, capture *paneCapture) *lockWaitRig {
	t.Helper()
	rig := newSeatRig(t)
	rig.openRun(t)
	rig.pane(t, false, 20*time.Second)
	rig.sessionAlive()
	return &lockWaitRig{seatRig: rig, capture: capture}
}

func TestWaveStatus_SeatHealth_ASeatWhoseTailShowsTheLockWaitNoteReadsWaitingOnLock(t *testing.T) {
	t.Parallel()
	capture := &paneCapture{text: lockWaitPane}
	rig := lockWaitSeatRig(t, capture)

	wantOneSeat(t, rig.statusJSON(t), "waiting-on-lock")
	if len(capture.calls) == 0 || capture.calls[0] != seatSocket+"/"+seatSession {
		t.Errorf("pane capture calls = %v, want the seat's own socket and session %s/%s", capture.calls, seatSocket, seatSession)
	}
}

func TestWaveStatus_SeatHealth_TheTextStatusPrintsTheWaitingLabelForSuchASeat(t *testing.T) {
	t.Parallel()
	rig := lockWaitSeatRig(t, &paneCapture{text: lockWaitPane})

	text := rig.statusText(t)
	if !seatLine(text, "waiting-on-lock") {
		t.Errorf("text status has no seat line naming tdd and waiting-on-lock:\n%s", text)
	}
	if seatLine(text, "blocked") {
		t.Errorf("text status still calls the lock-waiting seat blocked:\n%s", text)
	}
}

func TestWaveStatus_SeatHealth_ASeatWithNoNoteAndNoOutputReadsBlocked(t *testing.T) {
	t.Parallel()
	for name, capture := range map[string]*paneCapture{
		"an empty pane":                   {text: ""},
		"a bare prompt":                   {text: idlePane},
		"text that only mentions waiting": {text: unrelatedWaitPane},
		"a failed capture":                {err: errors.New("capture-pane: no server running")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rig := lockWaitSeatRig(t, capture)
			wantOneSeat(t, rig.statusJSON(t), "blocked")
			if text := rig.statusText(t); !seatLine(text, "blocked") || seatLine(text, "waiting-on-lock") {
				t.Errorf("text status for %s is not blocked:\n%s", name, text)
			}
		})
	}
}

func TestWaveStatus_SeatHealth_ADeliverableOutranksTheLockWaitNote(t *testing.T) {
	t.Parallel()
	rig := lockWaitSeatRig(t, &paneCapture{text: lockWaitPane})
	rig.deliver(t)

	wantOneSeat(t, rig.statusJSON(t), "idle")
}

func TestWaveStatus_SeatHealth_ADeadSessionKeepsItsZombieStateWhateverItsLastPaneSaid(t *testing.T) {
	t.Parallel()
	base := newSeatRig(t)
	base.openRun(t)
	base.pane(t, false, 20*time.Second)
	rig := &lockWaitRig{seatRig: base, capture: &paneCapture{text: lockWaitPane}}

	wantOneSeat(t, rig.statusJSON(t), "zombie")
}
