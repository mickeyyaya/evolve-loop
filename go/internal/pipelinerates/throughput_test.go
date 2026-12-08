package pipelinerates

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/qualitypanel"
)

var wave194Start = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func hours(h float64) time.Duration { return time.Duration(h * float64(time.Hour)) }

func shippedCycle(id int) (lanetime.Cycle, Cycle) {
	at := wave194Start
	span := func(phase string, length float64, gap float64) lanetime.Span {
		s := lanetime.Span{Phase: phase, Start: at, End: at.Add(hours(length))}
		at = s.End.Add(hours(gap))
		return s
	}
	spans := []lanetime.Span{span("build", 0.62, 0), span("audit", 0.62, 0.05), span("build", 1.765, 0), span("audit", 1.765, 0)}
	return lanetime.Cycle{ID: id, Spans: spans}, Cycle{ID: id, Wave: 194, Shipped: true}
}

func wastedCycle(id int, length float64) (lanetime.Cycle, Cycle) {
	return lanetime.Cycle{ID: id, Spans: []lanetime.Span{{Phase: "build", Start: wave194Start, End: wave194Start.Add(hours(length))}}}, Cycle{ID: id, Wave: 194}
}

func wave194Fixture(extra ...lanetime.Cycle) (WaveFlow, []Cycle) {
	window := 31*time.Hour + 11*time.Minute + 38*time.Second
	var lane []lanetime.Cycle
	var cycles []Cycle
	for id := 1; id <= 16; id++ {
		l, c := shippedCycle(id)
		lane, cycles = append(lane, l), append(cycles, c)
	}
	l, c := wastedCycle(17, 30.64)
	lane, cycles = append(lane, l), append(cycles, c)
	lane = append(lane, extra...)
	flow := WaveFlow{Wave: 194, Cycles: lane, Slots: lanetime.Slots{Window: window, CapacitySlotHours: 5 * window.Hours()}}
	return flow, cycles
}

func near(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

func TestThroughputIdentity_XEqualsTheShipsOverTheWindow(t *testing.T) {
	t.Parallel()
	flow, cycles := wave194Fixture()

	got := ThroughputOf(flow, cycles, nil)

	if got.Ships != 16 || !near(got.S, 5, 1e-9) || !near(got.U, 0.691, 5e-4) || !near(got.W, 6.735, 5e-4) || !near(got.X, 0.513, 5e-4) {
		t.Fatalf("wave 194 = %+v, want S 5, U 0.691, W 6.735, X 0.513 with 16 ships", got)
	}
	if want := 16 / flow.Slots.Window.Hours(); !near(got.X, want, 1e-12) {
		t.Errorf("X = %v, want the ships over the window %v", got.X, want)
	}
	if !near(got.X*got.W, got.S*got.U, 1e-12) {
		t.Errorf("X*W = %v, S*U = %v, want equal", got.X*got.W, got.S*got.U)
	}
}

func TestWSplit_FirstPassReworkWasteAndGapsSumToW(t *testing.T) {
	t.Parallel()
	flow, cycles := wave194Fixture()

	got := ThroughputOf(flow, cycles, nil)

	want := []struct {
		name      string
		got, want float64
	}{{"first pass", got.Split.FirstPass, 1.24}, {"rework", got.Split.Rework, 3.53}, {"waste", got.Split.Waste, 1.915}, {"gaps", got.Split.Gaps, 0.05}}
	for _, w := range want {
		if !near(w.got, w.want, 1e-6) {
			t.Errorf("%s = %v, want %v", w.name, w.got, w.want)
		}
	}
	if sum := got.Split.FirstPass + got.Split.Rework + got.Split.Waste + got.Split.Gaps; !near(sum, got.W, 1e-12) {
		t.Errorf("split sums to %v, want W %v", sum, got.W)
	}
}

func TestThroughput_AParkedCycleIsAWaitNotWork(t *testing.T) {
	t.Parallel()
	flow, cycles := wave194Fixture(lanetime.Cycle{ID: 18, Paused: true, Spans: []lanetime.Span{{Phase: "build", Start: wave194Start, End: wave194Start.Add(hours(10))}}})
	cycles = append(cycles, Cycle{ID: 18, Wave: 194})
	base, _ := wave194Fixture()
	want := ThroughputOf(base, cycles[:17], nil)

	got := ThroughputOf(flow, cycles, nil)

	if got.W != want.W || got.U != want.U || got.X != want.X || got.Split != want.Split {
		t.Errorf("a parked cycle moved the reading: got %+v, want %+v", got, want)
	}
	if !near(got.ParkedHours, 10, 1e-9) || got.Parked != 1 {
		t.Errorf("parked = %d cycles, %v h, want 1 cycle, 10 h", got.Parked, got.ParkedHours)
	}
	var found *qualitypanel.Reading
	for _, r := range got.Readings() {
		if r.Window == "wave:194/parked-lane-hours" {
			found = &r
		}
	}
	if found == nil || !near(found.Interval.Value, 10, 1e-9) || found.N != 1 {
		t.Errorf("parked reading = %+v, want 10 h over 1 cycle", found)
	}
}

func TestThroughput_TheBacklogTrendAndTheSizeTwinSitBesideX(t *testing.T) {
	t.Parallel()
	flow, cycles := wave194Fixture()
	sizes := map[int]float64{1: 2, 2: 4}

	got := ThroughputOf(flow, cycles, sizes)

	if got.Backlog != 1 {
		t.Errorf("backlog = %v, want 1 (17 started, 16 shipped)", got.Backlog)
	}
	if want := 6 / flow.Slots.Window.Hours(); !near(got.SizeWeightedX, want, 1e-12) || got.SizeKnown != 2 {
		t.Errorf("size twin = %v over %d ships, want %v over 2", got.SizeWeightedX, got.SizeKnown, want)
	}
	byWindow := map[string]qualitypanel.Reading{}
	for _, r := range got.Readings() {
		if r.Origin == "" || r.Source == "" || r.Method != qualitypanel.MethodCensus {
			t.Errorf("reading %+v lacks an origin, a source or the census method", r)
		}
		byWindow[r.Window] = r
	}
	for window, want := range map[string]struct {
		index string
		v     float64
	}{"wave:194/backlog-trend": {"PQ6", 1}, "wave:194/size-weighted-x": {"PQ6", got.SizeWeightedX}, "wave:194/x-per-hour": {"PQ6", got.X}, "wave:194/w-lane-hours": {"PQ5", got.W}, "wave:194/w-first-pass": {"PQ5", got.Split.FirstPass}, "wave:194/w-rework": {"PQ5", got.Split.Rework}, "wave:194/w-waste": {"PQ5", got.Split.Waste}, "wave:194/w-gaps": {"PQ5", got.Split.Gaps}, "wave:194/slots": {"PQ7", got.S}, "wave:194/lane-hours-over-capacity": {"PQ7", got.U}} {
		r, ok := byWindow[window]
		if !ok || r.Index != want.index || r.Interval.Value != want.v || r.N == 0 {
			t.Errorf("reading %s = %+v (present %v), want %s %v", window, r, ok, want.index, want.v)
		}
	}
}

func TestThroughput_AWaveWithNoShipOrNoWindowHasNoDataNotAZero(t *testing.T) {
	t.Parallel()
	_, wasted := wastedCycle(1, 2)
	lane, _ := wastedCycle(1, 2)

	noShip := ThroughputOf(WaveFlow{Wave: 3, Cycles: []lanetime.Cycle{lane}, Slots: lanetime.Slots{Window: time.Hour, CapacitySlotHours: 4}}, []Cycle{wasted}, nil)
	empty := ThroughputOf(WaveFlow{Wave: 4}, nil, nil)

	if noShip.W != 0 || noShip.X != 0 || noShip.Split.Waste != 0 {
		t.Errorf("no ship = %+v, want W, X and the split at 0", noShip)
	}
	for _, r := range noShip.Readings() {
		switch r.Window {
		case "wave:3/slots", "wave:3/lane-hours-over-capacity", "wave:3/backlog-trend":
			if r.N == 0 {
				t.Errorf("reading %s has no data, want data", r.Window)
			}
		default:
			if r.N != 0 {
				t.Errorf("reading %s has n %d, want no data without a ship", r.Window, r.N)
			}
		}
	}
	for _, r := range empty.Readings() {
		if r.N != 0 || r.Interval.Value != 0 {
			t.Errorf("empty wave reading %+v, want no data", r)
		}
	}
}

func TestThroughputReadings_GivesEveryWaveItsOwnCycles(t *testing.T) {
	t.Parallel()
	flow, cycles := wave194Fixture()
	lane, cycle := shippedCycle(30)
	cycle.Wave = 195
	other := WaveFlow{Wave: 195, Cycles: []lanetime.Cycle{lane}, Slots: lanetime.Slots{Window: 10 * time.Hour, CapacitySlotHours: 20}}

	readings := ThroughputReadings([]WaveFlow{flow, other}, append(cycles, cycle), nil)

	x := map[string]float64{}
	for _, r := range readings {
		if r.N > 0 && (r.Window == "wave:194/x-per-hour" || r.Window == "wave:195/x-per-hour") {
			x[r.Window] = r.Interval.Value
		}
	}
	if !near(x["wave:195/x-per-hour"], 0.1, 1e-9) || !near(x["wave:194/x-per-hour"], 16/flow.Slots.Window.Hours(), 1e-9) {
		t.Errorf("x per hour = %v, want 0.1 for wave 195 and the ships over the window for wave 194", x)
	}
}

func TestPackagesOfShips_CountsEachShippedCommitOnce(t *testing.T) {
	t.Parallel()
	show := ShipPaths(func(c string) ([]string, error) { return []string{"go/a/x.go", "go/b/y.go", "go/b/z.go"}, nil })

	counts, err := PackagesOfShips([]Cycle{{ID: 1, Shipped: true, Commit: "c"}, {ID: 2}, {ID: 3, Shipped: true}}, show)

	if err != nil || len(counts) != 1 || counts[1] != 2 {
		t.Errorf("counts %v, %v; want only cycle 1 with 2 packages", counts, err)
	}
}

func TestThroughput_AMainRedParkedCycleIsAWaitNotWork(t *testing.T) {
	t.Parallel()
	root := flowFixture(t)
	writeJSON(t, filepath.Join(root, ".evolve", "runs", "cycle-1", "run.json"), map[string]any{"shipped": true})
	writeLines(t, filepath.Join(root, ".evolve", "runs", "cycle-2", "signals.ndjson"),
		`{"ts":"2026-11-13T10:00:00Z","phase":"build","kind":"phase.dispatched"}`,
		`{"ts":"2026-11-13T11:30:00Z","phase":"build","kind":"phase.outcome","fields":{"verdict":"PASS"}}`,
		`{"ts":"2026-11-13T11:31:00Z","phase":"ship","kind":"ship.warning","code":"GATE_REPO_MAIN_RED_PARKED"}`)

	cycles, err := LoadCycles(root)
	if err != nil {
		t.Fatalf("LoadCycles: %v", err)
	}
	set, err := LoadWaveFlows(root)
	if err != nil {
		t.Fatalf("LoadWaveFlows: %v", err)
	}
	got := ThroughputOf(set.Flows[0], cycles, nil)
	if got.Ships != 1 || got.Started != 1 || got.Parked != 1 || !near(got.ParkedHours, 1.5, 1e-9) || !near(got.W, 1.0, 1e-9) {
		t.Errorf("wave 1 = %+v, want 1 ship, 1 started, 1 parked of 1.5h, W 1.0h", got)
	}
}

func TestThroughput_APausedCycleThatShipsStillCountsAsAShip(t *testing.T) {
	t.Parallel()
	flow, cycles := wave194Fixture()
	flow.Cycles[0].Paused = true

	got := ThroughputOf(flow, cycles, nil)

	if got.Ships != 16 || got.Started != 17 || got.Backlog != 1 || !near(got.X, 16/flow.Slots.Window.Hours(), 1e-12) {
		t.Errorf("paused shipper = ships %d, started %d, backlog %v, X %v; want 16, 17, 1 and the ships over the window", got.Ships, got.Started, got.Backlog, got.X)
	}
	if got.Parked != 1 || !near(got.ParkedHours, flow.Cycles[0].Lane().Hours(), 1e-9) {
		t.Errorf("parked = %d cycles, %v h, want its lane time as parked hours", got.Parked, got.ParkedHours)
	}
	if sum := got.Split.FirstPass + got.Split.Rework + got.Split.Waste + got.Split.Gaps; !near(sum, got.W, 1e-12) {
		t.Errorf("split sums to %v, want W %v", sum, got.W)
	}
}

func TestThroughput_NoWindowPublishesNoPerShipReading(t *testing.T) {
	t.Parallel()
	lane, cycle := shippedCycle(1)

	got := ThroughputOf(WaveFlow{Wave: 6, Cycles: []lanetime.Cycle{lane}}, []Cycle{cycle}, nil)

	for _, r := range got.Readings() {
		if r.Window != "wave:6/backlog-trend" && r.N != 0 {
			t.Errorf("reading %s has n %d, want no data without a window", r.Window, r.N)
		}
	}
}

func TestThroughput_ParkedHoursCountsEachParkedCycle(t *testing.T) {
	t.Parallel()
	span := []lanetime.Span{{Phase: "build", Start: wave194Start, End: wave194Start.Add(hours(2))}}
	flow := WaveFlow{Wave: 7, Cycles: []lanetime.Cycle{{ID: 1, Paused: true, Spans: span}, {ID: 2, Paused: true, Spans: span}}}

	got := ThroughputOf(flow, nil, nil)

	for _, r := range got.Readings() {
		if r.Window == "wave:7/parked-lane-hours" && (r.N != 2 || !near(r.Interval.Value, 4, 1e-9)) {
			t.Errorf("parked reading = %+v, want 4 h over 2 cycles", r)
		}
	}
}

func TestThroughput_SizeWeightedXWithNoWindowHasNoData(t *testing.T) {
	t.Parallel()
	lane, _ := shippedCycle(1)

	got := ThroughputOf(WaveFlow{Wave: 5, Cycles: []lanetime.Cycle{lane}}, []Cycle{{ID: 1, Wave: 5, Shipped: true}}, map[int]float64{1: 3})

	seen := false
	for _, r := range got.Readings() {
		if r.Window == "wave:5/size-weighted-x" {
			seen = true
			if r.N != 0 || r.Interval.Value != 0 {
				t.Errorf("size-weighted-x with no window = %+v, want no data", r)
			}
		}
	}
	if !seen {
		t.Fatal("missing wave:5/size-weighted-x reading")
	}
}

func TestThroughput_AWaveWhoseOnlyShipWasParkedHasNoXNotANaN(t *testing.T) {
	t.Parallel()
	lane, cycle := shippedCycle(1)
	lane.Paused = true

	got := ThroughputOf(WaveFlow{Wave: 8, Cycles: []lanetime.Cycle{lane}, Slots: lanetime.Slots{Window: time.Hour, CapacitySlotHours: 4}}, []Cycle{cycle}, nil)

	if got.Ships != 1 || got.U != 0 {
		t.Fatalf("parked ship = ships %d, U %v; want 1 ship and no work", got.Ships, got.U)
	}
	if math.IsNaN(got.X) || got.X != 0 || got.W != 0 {
		t.Errorf("parked ship = X %v, W %v; want both 0, never NaN", got.X, got.W)
	}
}
