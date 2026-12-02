package lanetime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var baseOrigin = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func sig(minute, second, pid int, kind, phase, code string, fields map[string]string) string {
	line := map[string]any{"ts": baseOrigin.Add(time.Duration(minute)*time.Minute + time.Duration(second)*time.Second).Format(time.RFC3339), "pid": pid, "kind": kind}
	if phase != "" {
		line["phase"] = phase
	}
	if code != "" {
		line["code"] = code
	}
	if fields != nil {
		line["fields"] = fields
	}
	b, _ := json.Marshal(line)
	return string(b)
}

func shipPassLines(pid int) []string {
	return []string{
		sig(0, 0, pid, "phase.dispatched", "ship", "", nil),
		sig(40, 0, pid, "phase.outcome", "ship", "", map[string]string{"verdict": "PASS"}),
	}
}

func grantLine(minute, pid int, holder string, waitMS int, outcome string) string {
	return sig(minute, 0, pid, "ship.warning", "ship", CodeShipWindowAcquired,
		map[string]string{"holder": holder, "wait_ms": fmt.Sprint(waitMS), "outcome": outcome})
}

func releaseLine(minute, pid int, holder string, holdMS int, outcome string) string {
	return sig(minute, 0, pid, "ship.warning", "ship", CodeShipWindowReleased,
		map[string]string{"holder": holder, "hold_ms": fmt.Sprint(holdMS), "outcome": outcome})
}

func writeRunDirs(t *testing.T, cycles map[int][]string) string {
	t.Helper()
	evolveDir := t.TempDir()
	for id, lines := range cycles {
		dir := filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", id))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, signalsFile), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return evolveDir
}

func baseOfDir(t *testing.T, cycles map[int][]string) ShipWindow {
	t.Helper()
	base, err := BaseOf(writeRunDirs(t, cycles), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return base.ShipWindow
}

func seconds(v *float64) string {
	if v == nil {
		return "null"
	}
	return fmt.Sprint(*v)
}

func TestBaseOf_TwoGrantsAndOneReleaseGiveTheTotalsAndTheirPercentiles(t *testing.T) {
	t.Parallel()
	lines := append(shipPassLines(5),
		grantLine(1, 5, "ship", 60000, "acquired"),
		grantLine(2, 6, "recovery", 30000, "acquired"),
		releaseLine(21, 5, "ship", 1200000, "released"),
	)

	w := baseOfDir(t, map[int][]string{3: lines})

	got := fmt.Sprintf("n=%d wait_total=%s p50=%s p90=%s hold_total=%s hold_p90=%s", w.N, seconds(w.WaitTotalS), seconds(w.WaitP50S), seconds(w.WaitP90S), seconds(w.HoldTotalS), seconds(w.HoldP90S))
	if want := "n=2 wait_total=90 p50=30 p90=60 hold_total=1200 hold_p90=1200"; got != want {
		t.Errorf("ship_window = %s, want %s", got, want)
	}
	if w.FirstCycle == nil || *w.FirstCycle != 3 {
		t.Errorf("first_cycle = %v, want 3", w.FirstCycle)
	}
}

func TestBaseOf_EachHolderGetsItsOwnEntryWithItsOwnWaitAndHold(t *testing.T) {
	t.Parallel()
	lines := append(shipPassLines(5),
		grantLine(1, 5, "ship", 60000, "acquired"),
		grantLine(2, 6, "recovery", 30000, "acquired"),
		releaseLine(21, 5, "ship", 1200000, "released"),
		releaseLine(22, 6, "recovery", 3000000, "released"),
	)

	w := baseOfDir(t, map[int][]string{3: lines})

	ship, recovery := w.ByHolder["ship"], w.ByHolder["recovery"]
	if got := fmt.Sprintf("%d %s %s", ship.N, seconds(ship.WaitTotalS), seconds(ship.HoldTotalS)); got != "1 60 1200" {
		t.Errorf("by_holder[ship] = %s, want n 1, wait 60, hold 1200", got)
	}
	if got := fmt.Sprintf("%d %s %s %s", recovery.N, seconds(recovery.WaitTotalS), seconds(recovery.HoldTotalS), seconds(recovery.HoldP90S)); got != "1 30 3000 3000" {
		t.Errorf("by_holder[recovery] = %s, want n 1, wait 30, hold 3000, hold p90 3000", got)
	}
	if len(w.ByHolder) != 2 {
		t.Errorf("by_holder has %d entries, want 2", len(w.ByHolder))
	}
}

func TestBaseOf_AGrantWithNoReleaseIsOpenOnlyWhenItsHolderScopeEndedAfterIt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		holder          string
		later           []string
		open, abandoned int
	}{
		"recovery then a later dispatch of another phase": {"recovery", []string{sig(5, 0, 7, "phase.dispatched", "build", "", nil)}, 1, 0},
		"recovery then the ship outcome":                  {"recovery", []string{sig(5, 0, 7, "phase.outcome", "ship", "", map[string]string{"verdict": "PASS"})}, 1, 0},
		"recovery then only other lines of the process": {"recovery", []string{
			sig(5, 0, 7, "ledger.appended", "", "", nil),
			sig(6, 0, 7, "ship.warning", "ship", "ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN", nil),
		}, 0, 1},
		"recovery then a dispatch of the ship phase":  {"recovery", []string{sig(5, 0, 7, "phase.dispatched", "ship", "", nil)}, 0, 1},
		"ship then the ship outcome":                  {"ship", []string{sig(5, 0, 7, "phase.aborted", "ship", "", nil)}, 1, 0},
		"ship then a dispatch of another phase":       {"ship", []string{sig(5, 0, 7, "phase.dispatched", "build", "", nil)}, 0, 1},
		"another process wrote a later scope end":     {"recovery", []string{sig(5, 0, 8, "phase.dispatched", "build", "", nil)}, 0, 1},
		"the scope end came before the grant":         {"ship", []string{sig(-1, 0, 7, "phase.outcome", "ship", "", map[string]string{"verdict": "FAIL"})}, 0, 1},
		"nothing else from the process after a grant": {"ship", nil, 0, 1},
		"the scope end in the second of the grant":    {"ship", []string{sig(1, 0, 7, "phase.outcome", "ship", "", map[string]string{"verdict": "PASS"})}, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			lines := append([]string{grantLine(1, 7, tc.holder, 1000, "acquired")}, tc.later...)

			w := baseOfDir(t, map[int][]string{1: lines})

			if w.OpenHolds != tc.open || w.AbandonedHolds != tc.abandoned {
				t.Errorf("open_holds %d, abandoned_holds %d; want %d and %d", w.OpenHolds, w.AbandonedHolds, tc.open, tc.abandoned)
			}
		})
	}
}

func TestBaseOf_ACancelledOrFailedGrantIsUnleasedAndNeverAHold(t *testing.T) {
	t.Parallel()
	lines := []string{
		grantLine(1, 5, "ship", 30000, "cancelled"),
		grantLine(2, 5, "ship", 0, "error"),
		grantLine(3, 5, "ship", 10000, "acquired"),
		releaseLine(4, 5, "ship", 60000, "released"),
	}

	w := baseOfDir(t, map[int][]string{1: lines})

	if w.N != 3 || w.Unleased != 2 || w.OpenHolds != 0 || w.AbandonedHolds != 0 {
		t.Errorf("n %d unleased %d open %d abandoned %d; want 3, 2, 0, 0", w.N, w.Unleased, w.OpenHolds, w.AbandonedHolds)
	}
	if seconds(w.WaitTotalS) != "40" {
		t.Errorf("wait_total_s = %s, want 40 over every grant line", seconds(w.WaitTotalS))
	}
}

func checkOf(w ShipWindow, name string) (bool, bool) {
	for _, c := range w.Checks {
		if c.Name == name {
			return c.Pass, true
		}
	}
	return false, false
}

func TestBaseOf_ChecksFailForAnOpenHoldAndForAReleaseWithNoGrant(t *testing.T) {
	t.Parallel()
	open := baseOfDir(t, map[int][]string{1: append(shipPassLines(7), grantLine(1, 7, "ship", 0, "acquired"), sig(5, 0, 7, "phase.outcome", "ship", "", nil))})
	orphan := baseOfDir(t, map[int][]string{1: append(shipPassLines(7), releaseLine(1, 7, "ship", 1000, "released"))})

	if pass, ok := checkOf(open, "open_holds_zero"); !ok || pass || open.Citable {
		t.Errorf("open hold: check open_holds_zero pass=%v present=%v citable=%v, want a failed check and no citation", pass, ok, open.Citable)
	}
	if pass, ok := checkOf(orphan, "release_has_grant"); !ok || pass || orphan.Citable {
		t.Errorf("orphan release: check release_has_grant pass=%v present=%v citable=%v, want a failed check and no citation", pass, ok, orphan.Citable)
	}
}

func TestBaseOf_ACleanAbandonedHoldStaysCitable(t *testing.T) {
	t.Parallel()

	w := baseOfDir(t, map[int][]string{1: append(shipPassLines(5), grantLine(1, 7, "ship", 0, "acquired"))})

	if w.AbandonedHolds != 1 || w.OpenHolds != 0 || !w.Citable {
		t.Errorf("abandoned %d open %d citable %v; want 1, 0, true", w.AbandonedHolds, w.OpenHolds, w.Citable)
	}
	for _, name := range []string{"open_holds_zero", "release_has_grant"} {
		if pass, ok := checkOf(w, name); !ok || !pass {
			t.Errorf("check %s pass=%v present=%v, want a passing check", name, pass, ok)
		}
	}
}

func TestBaseOf_CoverageIsTheShipPassCyclesThatHaveAGrant(t *testing.T) {
	t.Parallel()
	granted := append(shipPassLines(5), grantLine(1, 5, "ship", 0, "acquired"), releaseLine(2, 5, "ship", 1000, "released"))
	bare := shipPassLines(6)

	half := baseOfDir(t, map[int][]string{1: granted, 2: bare})
	full := baseOfDir(t, map[int][]string{1: granted, 2: granted})

	if half.Markers != 2 || half.Coverage == nil || *half.Coverage != 0.5 || half.Citable {
		t.Errorf("one of two ship passes with a grant: markers %d coverage %v citable %v; want 2, 0.5, false", half.Markers, half.Coverage, half.Citable)
	}
	if full.Markers != 2 || full.Coverage == nil || *full.Coverage != 1.0 || !full.Citable {
		t.Errorf("both ship passes with a grant: markers %d coverage %v citable %v; want 2, 1.0, true", full.Markers, full.Coverage, full.Citable)
	}
}

func TestBaseOf_FirstCycleIsTheLowestCycleWithAWindowLine(t *testing.T) {
	t.Parallel()
	granted := []string{grantLine(1, 5, "ship", 0, "acquired"), releaseLine(2, 5, "ship", 1000, "released")}

	w := baseOfDir(t, map[int][]string{1: {sig(0, 0, 5, "ledger.appended", "", "", nil)}, 2: granted, 3: granted})

	if w.FirstCycle == nil || *w.FirstCycle != 2 {
		t.Errorf("first_cycle = %v, want 2: the first cycle with a window line, not the last", w.FirstCycle)
	}
}

func TestBaseOf_AReleaseOnlyCycleIsTheFirstCycle(t *testing.T) {
	t.Parallel()

	w := baseOfDir(t, map[int][]string{1: {releaseLine(1, 5, "ship", 1000, "released")}, 2: {grantLine(1, 5, "ship", 0, "acquired")}})

	if w.FirstCycle == nil || *w.FirstCycle != 1 {
		t.Errorf("first_cycle = %v, want 1: a release line is a window line", w.FirstCycle)
	}
}

func TestBaseOf_AMalformedWaitOrHoldIsNoSecondsAndNeverAZero(t *testing.T) {
	t.Parallel()
	lines := []string{
		sig(1, 0, 5, "ship.warning", "ship", CodeShipWindowAcquired, map[string]string{"holder": "ship", "wait_ms": "soon", "outcome": "acquired"}),
		sig(2, 0, 5, "ship.warning", "ship", CodeShipWindowReleased, map[string]string{"holder": "ship", "hold_ms": "", "outcome": "released"}),
	}

	w := baseOfDir(t, map[int][]string{1: lines})

	if w.N != 1 || w.WaitTotalS != nil || w.WaitP90S != nil || w.HoldTotalS != nil || w.HoldP90S != nil {
		t.Errorf("n %d wait_total %v hold_total %v; want n 1 and null seconds for lines that do not parse", w.N, w.WaitTotalS, w.HoldTotalS)
	}
}

func TestBaseOf_AMalformedLineDoesNotHideTheSecondsOfItsNeighbours(t *testing.T) {
	t.Parallel()
	lines := []string{
		sig(1, 0, 5, "ship.warning", "ship", CodeShipWindowAcquired, map[string]string{"holder": "ship", "wait_ms": "x", "outcome": "acquired"}),
		grantLine(2, 5, "ship", 4000, "acquired"),
	}

	w := baseOfDir(t, map[int][]string{1: lines})

	if w.N != 2 || seconds(w.WaitTotalS) != "4" || seconds(w.WaitP50S) != "4" {
		t.Errorf("n %d wait_total %s p50 %s; want 2, 4 and 4 over the one line that parses", w.N, seconds(w.WaitTotalS), seconds(w.WaitP50S))
	}
}

func TestBaseOf_ACycleWithoutAShipPassIsNoMarkerAndItsGrantsStillCount(t *testing.T) {
	t.Parallel()
	failed := []string{
		sig(0, 0, 5, "phase.dispatched", "ship", "", nil),
		sig(9, 0, 5, "phase.outcome", "ship", "", map[string]string{"verdict": "FAIL"}),
		grantLine(1, 5, "ship", 1000, "acquired"),
		releaseLine(2, 5, "ship", 1000, "released"),
	}

	w := baseOfDir(t, map[int][]string{1: failed})

	if w.N != 1 || w.Markers != 0 || w.Coverage != nil || w.Citable {
		t.Errorf("n %d markers %d coverage %v citable %v; want 1, 0, null, false", w.N, w.Markers, w.Coverage, w.Citable)
	}
	if _, err := json.Marshal(w); err != nil {
		t.Errorf("a window with no marker does not encode: %v", err)
	}
}

func TestBaseOf_NoWindowSignalGivesNullsAndNeverZeros(t *testing.T) {
	t.Parallel()

	w := baseOfDir(t, map[int][]string{1: shipPassLines(5), 2: shipPassLines(6)})

	if w.N != 0 || w.Markers != 2 || w.Coverage == nil || *w.Coverage != 0 || w.Citable || w.FirstCycle != nil {
		t.Errorf("n %d markers %d coverage %v citable %v first %v; want 0, 2, 0, false, null", w.N, w.Markers, w.Coverage, w.Citable, w.FirstCycle)
	}
	for name, v := range map[string]*float64{"wait_total_s": w.WaitTotalS, "wait_p50_s": w.WaitP50S, "wait_p90_s": w.WaitP90S, "hold_total_s": w.HoldTotalS, "hold_p90_s": w.HoldP90S} {
		if v != nil {
			t.Errorf("%s = %v, want null with no grant", name, *v)
		}
	}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"checks":[]`, `"by_holder":{}`, `"first_cycle":null`, `"wait_total_s":null`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("json %s lacks %s", raw, want)
		}
	}
}

func TestBaseOf_FloorAndCeilingBoundTheCycles(t *testing.T) {
	t.Parallel()
	dir := writeRunDirs(t, map[int][]string{
		1: append(shipPassLines(5), grantLine(1, 5, "ship", 1000, "acquired")),
		2: append(shipPassLines(5), grantLine(1, 5, "ship", 2000, "acquired")),
		3: append(shipPassLines(5), grantLine(1, 5, "ship", 4000, "acquired")),
	})

	base, err := BaseOf(dir, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	if w := base.ShipWindow; w.N != 1 || seconds(w.WaitTotalS) != "2" || w.Markers != 1 {
		t.Errorf("cycles (1,2] gave n %d wait %s markers %d; want only cycle 2", w.N, seconds(w.WaitTotalS), w.Markers)
	}
}

func TestBaseOf_SkipsMalformedLinesAndRunDirsWithoutSignals(t *testing.T) {
	t.Parallel()
	dir := writeRunDirs(t, map[int][]string{1: append(shipPassLines(5), "{not json", grantLine(1, 5, "ship", 1000, "acquired"))})
	if err := os.MkdirAll(filepath.Join(dir, "runs", "cycle-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "runs", "not-a-cycle"), 0o755); err != nil {
		t.Fatal(err)
	}

	base, err := BaseOf(dir, 0, 0)

	if err != nil || base.ShipWindow.N != 1 || base.ShipWindow.Markers != 1 {
		t.Errorf("BaseOf = n %d markers %d err %v; want the one readable cycle", base.ShipWindow.N, base.ShipWindow.Markers, err)
	}
}

func TestBaseOf_AnUnreadableRunsDirIsAnError(t *testing.T) {
	t.Parallel()

	if _, err := BaseOf(t.TempDir(), 0, 0); err == nil {
		t.Error("BaseOf of a directory with no runs dir returned no error")
	}
}

func TestBaseOf_AnUnreadableSignalsFileIsAnError(t *testing.T) {
	t.Parallel()
	dir := writeRunDirs(t, map[int][]string{1: shipPassLines(5)})
	if err := os.Remove(filepath.Join(dir, "runs", "cycle-1", signalsFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "runs", "cycle-1", signalsFile), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := BaseOf(dir, 0, 0); err == nil {
		t.Error("BaseOf with a signals file that is a directory returned no error")
	}
}

func TestBase_TheJSONShapeKeepsTheChecksAndTheHolderEntries(t *testing.T) {
	t.Parallel()
	wait, hold := 90.0, 1140.0
	in := Base{ShipWindow: ShipWindow{
		N:        1,
		Checks:   []BaseCheck{{Name: "open_holds_zero", Pass: true}},
		ByHolder: map[string]HolderWindow{"ship": {N: 1, WaitTotalS: &wait, HoldTotalS: &hold}},
	}}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Base
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}

	ship := out.ShipWindow.ByHolder["ship"]
	if len(out.ShipWindow.Checks) != 1 || out.ShipWindow.Checks[0].Name != "open_holds_zero" || !out.ShipWindow.Checks[0].Pass ||
		ship.N != 1 || ship.WaitTotalS == nil || *ship.WaitTotalS != 90 || ship.WaitP50S != nil {
		t.Errorf("round trip lost data: %s", raw)
	}
	for _, key := range []string{`"ship_window"`, `"by_holder"`, `"wait_p50_s":null`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("json %s lacks %s", raw, key)
		}
	}
}

func TestPercentile_IsTheNearestRank(t *testing.T) {
	t.Parallel()
	values := []float64{40, 10, 30, 20, 50}

	for p, want := range map[float64]float64{0.5: 30, 0.9: 50, 0.2: 10, 1.0: 50} {
		if got := percentile(values, p); got != want {
			t.Errorf("percentile(%v) = %v, want %v", p, got, want)
		}
	}
	if values[0] != 40 {
		t.Error("percentile sorted the caller's slice")
	}
}
