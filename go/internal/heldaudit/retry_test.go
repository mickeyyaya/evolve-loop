package heldaudit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/heldproposal"
)

var errProbe = errors.New("probe failed")

func (h *harness) waitReport(t *testing.T, reason string) {
	t.Helper()
	wait := heldproposal.AuditReport{Cycle: 7, Tree: h.rec.Tree, DiffSHA256: h.rec.DiffSHA256, Verdict: heldproposal.AuditWait, Reason: reason + ": earlier"}
	if err := heldproposal.WriteAuditReport(h.dir, wait, nil); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) sweep(busy func() (bool, error)) Sweep {
	return Sweep{Dispatcher: h.dispatcher(), Workspace: func(int) string { return h.dir }, Busy: busy}
}

func free() (bool, error) { return false, nil }

func TestSweep_AShipWindowWaitWithTheWindowFreeGetsARealReport(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	h.waitReport(t, heldproposal.WaitShipWindowHeld)

	got, err := h.sweep(free).Run(context.Background())

	if err != nil || got != (Summary{Retried: 1}) {
		t.Fatalf("summary %+v err %v, want one retry", got, err)
	}
	if r := h.report(t); r.Verdict != heldproposal.AuditPass || h.seatCalls != 1 {
		t.Errorf("report %+v seat calls %d, want a PASS from one seat run", r, h.seatCalls)
	}
}

func TestSweep_ABusyWindowOrShipLockDispatchesNothingAndKeepsTheWait(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	h.waitReport(t, heldproposal.WaitShipWindowHeld)

	got, err := h.sweep(func() (bool, error) { return true, nil }).Run(context.Background())

	if err != nil || got != (Summary{Skipped: 1}) {
		t.Fatalf("summary %+v err %v, want one skip", got, err)
	}
	if r := h.report(t); r.Verdict != heldproposal.AuditWait || h.seatCalls != 0 {
		t.Errorf("report %+v seat calls %d, want the WAIT kept and no seat run", r, h.seatCalls)
	}
}

func TestSweep_AFailedBusyProbeSkipsTheRecordAndReturnsTheError(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	h.waitReport(t, heldproposal.WaitPortNotWired)

	got, err := h.sweep(func() (bool, error) { return false, errProbe }).Run(context.Background())

	if !errors.Is(err, errProbe) || got != (Summary{Skipped: 1}) || h.seatCalls != 0 {
		t.Errorf("summary %+v err %v seat calls %d, want a skip and the probe error", got, err, h.seatCalls)
	}
}

func TestSweep_ADecidedReportOrAnOtherWaitIsNeverDispatchedAgain(t *testing.T) {
	t.Parallel()
	decided := newHarness(t, "claude")
	if err := decided.dispatch(t); err != nil {
		t.Fatal(err)
	}
	other := newHarness(t, "claude")
	other.waitReport(t, heldproposal.WaitSeatFailed)
	none := newHarness(t, "claude")
	calls := decided.seatCalls

	for name, h := range map[string]*harness{"decided": decided, "other wait": other, "no report": none} {
		got, err := h.sweep(free).Run(context.Background())
		if err != nil || got != (Summary{}) {
			t.Errorf("%s: summary %+v err %v, want an empty sweep", name, got, err)
		}
	}
	if decided.seatCalls != calls || other.seatCalls != 0 || none.seatCalls != 0 {
		t.Error("a decided report, another wait or no report launched a seat")
	}
}

func TestSweep_APortNotWiredWaitIsRetried(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	h.waitReport(t, heldproposal.WaitPortNotWired)

	got, err := h.sweep(free).Run(context.Background())

	if err != nil || got != (Summary{Retried: 1}) || h.seatCalls != 1 {
		t.Errorf("summary %+v err %v seat calls %d, want one retry", got, err, h.seatCalls)
	}
}

func TestSweep_ADispatchThatRefusesTheSeatFamilyIsCountedAsFailed(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	h.waitReport(t, heldproposal.WaitShipWindowHeld)
	h.outcome.CLI = "claude-tmux"

	got, err := h.sweep(free).Run(context.Background())

	if !errors.Is(err, heldproposal.ErrAuditBuilderFamily) || got != (Summary{Failed: 1}) {
		t.Errorf("summary %+v err %v, want one failure that names the builder family", got, err)
	}
}

func TestSweep_ACorruptAuditReportIsReportedAndNeverDispatched(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	if err := os.WriteFile(heldproposal.AuditReportPath(h.dir, 7), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := h.sweep(free).Run(context.Background())

	if err == nil || got != (Summary{}) || h.seatCalls != 0 {
		t.Errorf("summary %+v err %v seat calls %d, want the read error and no dispatch", got, err, h.seatCalls)
	}
}

func TestSweep_ARecordThatIsNotHeldIsLeftAlone(t *testing.T) {
	t.Parallel()
	h := newHarness(t, "claude")
	h.waitReport(t, heldproposal.WaitShipWindowHeld)
	h.rec.Status = heldproposal.StatusApproved
	if err := heldproposal.WriteRecord(h.dir, h.rec); err != nil {
		t.Fatal(err)
	}

	got, err := h.sweep(free).Run(context.Background())

	if err != nil || got != (Summary{}) || h.seatCalls != 0 {
		t.Errorf("summary %+v err %v seat calls %d, want an empty sweep", got, err, h.seatCalls)
	}
}

func TestSweep_AnUnreadableHoldDirectoryIsAnError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "landing"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Sweep{Dispatcher: Dispatcher{EvolveDir: dir}, Busy: free}

	if _, err := s.Run(context.Background()); err == nil {
		t.Error("want an error for an unreadable hold directory")
	}
}
