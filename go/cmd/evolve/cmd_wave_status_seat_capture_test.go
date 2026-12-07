package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func TestWaveStatus_SeatHealth_DefaultCaptureReadsLockWaitFromARealTmuxPane(t *testing.T) {
	t.Parallel()
	seat := newRealTmuxSeat(t)
	cmdStr := fmt.Sprintf("printf '%%s\\n' '[verify] single-flight: waiting 42s %s (another process holds it)'; sleep 600", verifylock.WaitNoteText)
	seat.tmux(t, "new-session", "-d", "-s", seat.session, "sh", "-c", cmdStr)
	seat.writePane(t, false)

	def := defaultBridgeSessionsDeps()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	var got string
	for attempt := 0; attempt < 40; attempt++ {
		if out, err := def.capturePane(context.Background(), seat.socket, seat.session); err == nil && strings.Contains(out, verifylock.WaitNoteText) {
			got = out
			break
		}
		<-tick.C
	}
	if !strings.Contains(got, verifylock.WaitNoteText) {
		t.Fatalf("capturePane did not observe wait note on %s/%s; last=%q", seat.socket, seat.session, got)
	}

	h := newWaveHarness()
	d := seat.rig.deps()
	d.capturePane = def.capturePane
	h.seatDeps = &d
	if rc := h.run("status", "--project-root", seat.rig.plane.root); rc != 0 {
		t.Fatalf("wave status exit %d; stderr=%s", rc, h.stderr.String())
	}
	if !seatLine(h.stdout.String(), "waiting-on-lock") {
		t.Errorf("wave status text missing waiting-on-lock:\n%s", h.stdout.String())
	}

	if _, err := def.capturePane(context.Background(), seat.socket, "no-such-session"); err == nil {
		t.Error("capturePane on missing session succeeded, want error")
	}
}
