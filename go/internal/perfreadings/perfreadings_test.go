package perfreadings

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

var clock = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func stamp(offset time.Duration) string { return clock.Add(offset).Format(time.RFC3339Nano) }

func line(offset time.Duration, kind, phase, fields string) string {
	return fmt.Sprintf(`{"ts":%q,"kind":%q,"phase":%q,"fields":%s}`+"\n", stamp(offset), kind, phase, fields)
}

func span(from, to time.Duration, phase string) string {
	return line(from, "phase.dispatched", phase, "{}") + line(to, "phase.outcome", phase, `{"verdict":"PASS"}`)
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := atomicwrite.Bytes(path, []byte(body)); err != nil {
		t.Fatal(err)
	}
}

func fixtureWave(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".evolve")
	end := clock.Add(2 * time.Hour)
	rec := wave.Record{Number: 7, CycleFloor: 0, PID: 41, StartedAt: clock, EndedAt: &end}
	if err := wave.NewStore(dir).Save(rec); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "signals.ndjson"),
		fmt.Sprintf(`{"ts":%q,"pid":41,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"2","target":"4"}}`+"\n", stamp(0)))
	cycle1 := filepath.Join(dir, "runs", "cycle-1")
	put(t, filepath.Join(cycle1, "signals.ndjson"),
		span(0, 10*time.Minute, "build")+span(10*time.Minute, 20*time.Minute, "ship")+
			line(12*time.Minute, "gate.passed", "ship", "{}")+
			`{"ts":"`+stamp(15*time.Minute)+`","code":"HOST_VERIFY_LOCK_WAIT","fields":{"wait_ms":"30000"}}`+"\n"+
			`{"ts":"`+stamp(16*time.Minute)+`","code":"HOST_VERIFY_LOCK_WAIT","fields":{"wait_ms":"60000"}}`+"\n")
	put(t, filepath.Join(cycle1, "phase-timing.json"),
		`[{"phase":"build","duration_ms":600000,"boot_ms":4500,"verdict":"PASS","cost_usd":0,"attempt_count":3}]`)
	put(t, filepath.Join(cycle1, "llm-calls.ndjson"),
		fmt.Sprintf(`{"ts":%q,"phase":"build","cli":"claude","started_at":%q,"ended_at":%q}`+"\n", stamp(time.Minute), stamp(time.Minute), stamp(2*time.Minute)))
	put(t, filepath.Join(filepath.Join(dir, "runs", "cycle-2"), "signals.ndjson"), span(0, 5*time.Minute, "scout"))
	return dir
}

var cycleOfLane = map[string]int{"cycle-1": 1, "cycle-2": 2, "": 0}

func readRows(t *testing.T, path string) []Row {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var rows []Row
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r Row
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line %q is not JSON: %v", sc.Text(), err)
		}
		rows = append(rows, r)
	}
	return rows
}

func find(rows []Row, block, lane string) []Row {
	var out []Row
	for _, r := range rows {
		if r.Block == block && r.Lane == lane {
			out = append(out, r)
		}
	}
	return out
}

func TestWrite_TwoLanesWriteARowForEachBlockAndLane(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "waves", "wave-7", FileName); path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
	rows := readRows(t, path)
	for _, b := range blocks {
		lanes := []string{"cycle-1", "cycle-2"}
		if b.scope == waveScope {
			lanes = []string{""}
		}
		for _, lane := range lanes {
			if got := find(rows, b.id, lane); len(got) == 0 {
				t.Errorf("block %s lane %q has no row", b.id, lane)
			}
		}
	}
	if len(blocks) != 16 {
		t.Fatalf("the table holds %d blocks, want 16", len(blocks))
	}
	for i, b := range blocks {
		if want := fmt.Sprintf("BB%d", i+1); b.id != want {
			t.Errorf("blocks[%d].id = %s, want %s", i, b.id, want)
		}
	}
}

func TestWrite_ReadingsCarryTheValuesOfTheirSources(t *testing.T) {
	t.Parallel()
	path, err := Write(fixtureWave(t))
	if err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, path)
	cases := []struct {
		block, lane, sli, phase string
		value                   float64
		n, attempt              int
		unit                    string
	}{
		{"BB1", "cycle-1", "boot_s", "build", 4.5, 1, 0, "s"},
		{"BB6", "cycle-1", "ship_wall_s", "ship", 600, 1, 0, "s"},
		{"BB7", "cycle-1", "lock_wait_s", "", 90, 2, 0, "s"},
		{"BB13", "cycle-1", "llm_calls", "", 1, 1, 0, "count"},
		{"BB2", "cycle-1", "attempt_count", "build", 3, 1, 3, "count"},
		{"BB2", "cycle-2", "phase_wall_s", "scout", 300, 1, 0, "s"},
		{"BB12", "", "live_share", "", 0.5, 1, 0, "ratio"},
	}
	for _, c := range cases {
		var hit *Row
		for _, r := range find(rows, c.block, c.lane) {
			if r.SLI == c.sli && r.Phase == c.phase {
				hit = &r
			}
		}
		if hit == nil {
			t.Errorf("%s %s: no row with sli %s phase %q in %v", c.block, c.lane, c.sli, c.phase, find(rows, c.block, c.lane))
			continue
		}
		if hit.Value != c.value || hit.N != c.n || hit.Attempt != c.attempt || hit.Unit != c.unit || hit.State != StateOK || hit.Wave != 7 {
			t.Errorf("%s %s = %+v, want value %v n %d attempt %d unit %s state ok wave 7", c.block, c.lane, *hit, c.value, c.n, c.attempt, c.unit)
		}
		if want := cycleOfLane[c.lane]; hit.Cycle != want {
			t.Errorf("%s %s cycle = %d, want %d", c.block, c.lane, hit.Cycle, want)
		}
	}
}

func TestWrite_ABlockWithNoSourceWritesAMissingRow(t *testing.T) {
	t.Parallel()
	path, err := Write(fixtureWave(t))
	if err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, path)
	missing := []struct{ block, lane string }{
		{"BB3", "cycle-1"}, {"BB3", "cycle-2"}, {"BB4", "cycle-1"}, {"BB8", "cycle-2"},
		{"BB9", "cycle-1"}, {"BB10", "cycle-1"}, {"BB15", "cycle-2"}, {"BB5", ""}, {"BB11", ""}, {"BB14", ""}, {"BB16", ""},
		{"BB1", "cycle-2"}, {"BB7", "cycle-2"}, {"BB13", "cycle-2"}, {"BB6", "cycle-2"},
	}
	for _, m := range missing {
		got := find(rows, m.block, m.lane)
		if len(got) != 1 {
			t.Errorf("%s %q: %d rows, want one missing row", m.block, m.lane, len(got))
			continue
		}
		r := got[0]
		if r.State != StateMissing || r.Value != 0 || r.N != 0 || r.SLI == "" || r.Unit == "" {
			t.Errorf("%s %q = %+v, want state missing, value 0, n 0, a named sli and unit", m.block, m.lane, r)
		}
		if want := cycleOfLane[m.lane]; r.Cycle != want {
			t.Errorf("%s %q cycle = %d, want %d", m.block, m.lane, r.Cycle, want)
		}
	}
}

func TestWrite_AWaveWithNoLaneWritesAMissingRowForEachLaneBlock(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), ".evolve")
	if err := wave.NewStore(dir).Save(wave.Record{Number: 2, StartedAt: clock}); err != nil {
		t.Fatal(err)
	}
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, path)
	for _, b := range blocks {
		got := find(rows, b.id, "")
		if len(got) != 1 || got[0].State != StateMissing {
			t.Errorf("block %s: rows %v, want one missing row with an empty lane", b.id, got)
		}
	}
}

func TestWrite_TheFileIsNDJSONWithTheExactFieldNames(t *testing.T) {
	t.Parallel()
	path, err := Write(fixtureWave(t))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Fatal("the file does not end with a newline")
	}
	want := []string{"attempt", "block", "cycle", "lane", "n", "phase", "sli", "state", "unit", "value", "wave"}
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal(l, &m); err != nil {
			t.Fatalf("line %q is not one JSON object: %v", l, err)
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, want) {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
}

func TestWrite_AWaveRecordIsRequired(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), ".evolve")
	path, err := Write(dir)
	if err != nil || path != "" {
		t.Fatalf("path %q, err %v; want no file and no error for a project with no wave", path, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "waves")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a wave directory exists: %v", statErr)
	}
}

func TestWrite_AnUnreadableRecordIsReported(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), ".evolve")
	put(t, filepath.Join(dir, "waves", "wave-1.json"), "{not json")
	path, err := Write(dir)
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) || path != "" {
		t.Fatalf("path %q, err %v; want a JSON syntax error and no file", path, err)
	}
}

func TestWrite_AnUnreadableTimingFileIsReportedAndTheFileIsStillWritten(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	put(t, filepath.Join(dir, "runs", "cycle-1", "phase-timing.json"), "{not json")
	path, err := Write(dir)
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatalf("err = %v, want a JSON syntax error", err)
	}
	rows := readRows(t, path)
	if got := find(rows, "BB1", "cycle-1"); len(got) != 1 || got[0].State != StateMissing {
		t.Fatalf("BB1 cycle-1 = %v, want one missing row", got)
	}
	if got := find(rows, "BB6", "cycle-1"); len(got) != 1 || got[0].State != StateOK {
		t.Fatalf("BB6 cycle-1 = %v, want the ship reading to survive", got)
	}
}

func TestWrite_AWriteFailureReturnsTheError(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	put(t, filepath.Join(dir, "waves", "wave-7"), "a file where the wave directory belongs")
	path, err := Write(dir)
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || path != "" {
		t.Fatalf("path %q, err %v; want a path error and no file", path, err)
	}
}

func TestWrite_AnOpenWaveReadsUntilNow(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	open := wave.Record{Number: 7, PID: 41, StartedAt: clock}
	if err := wave.NewStore(dir).Save(open); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "signals.ndjson"),
		fmt.Sprintf(`{"ts":%q,"pid":41,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"2","target":"4"}}`+"\n", stamp(0))+
			fmt.Sprintf(`{"ts":%q,"pid":41,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"4","target":"4"}}`+"\n", stamp(time.Hour)))
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := find(readRows(t, path), "BB12", "")
	if len(got) != 1 || got[0].State != StateOK || got[0].Value != 0.5 {
		t.Fatalf("BB12 = %v, want live share 0.5 ok, the value the wave check gives an open wave", got)
	}
}

func TestWrite_ALaneOutsideTheWaveBoundsIsLeftOut(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	next := wave.Record{Number: 8, CycleFloor: 1, StartedAt: clock.Add(time.Hour)}
	prev := wave.Record{Number: 7, CycleFloor: 0, StartedAt: clock}
	for _, r := range []wave.Record{prev, next} {
		if err := wave.NewStore(dir).Save(r); err != nil {
			t.Fatal(err)
		}
	}
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, path)
	if filepath.Base(filepath.Dir(path)) != "wave-8" {
		t.Fatalf("path = %s, want the newest wave", path)
	}
	if len(find(rows, "BB1", "cycle-1")) != 0 || len(find(rows, "BB1", "cycle-2")) == 0 {
		t.Fatalf("wave 8 holds cycle 2 only; rows: %v", rows)
	}
}

var errMarshal = errors.New("marshal refused")

func TestWrite_AnEncodeFailureReturnsTheErrorAndWritesNoFile(t *testing.T) {
	dir := fixtureWave(t)
	prev := marshalRow
	marshalRow = func(Row) ([]byte, error) { return nil, errMarshal }
	t.Cleanup(func() { marshalRow = prev })
	path, err := Write(dir)
	if !errors.Is(err, errMarshal) || path != "" {
		t.Fatalf("path %q, err %v; want the marshal error and no file", path, err)
	}
	if _, statErr := os.Stat(Path(dir, 7)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the readings file exists after an encode failure: %v", statErr)
	}
}

func TestWrite_AnUnreadableCycleOutsideTheWaveLeavesTheLaneRowsIntact(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	next := wave.Record{Number: 8, CycleFloor: 1, StartedAt: clock.Add(time.Hour)}
	if err := wave.NewStore(dir).Save(next); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "runs", "cycle-1", "signals.ndjson")
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := find(readRows(t, path), "BB2", "cycle-2")
	if len(got) != 1 || got[0].State != StateOK || got[0].Phase != "scout" {
		t.Fatalf("BB2 of cycle-2 = %v, want the scout span ok", got)
	}
}

func TestWrite_ASilentTimingEntryWritesNoBootAndNoAttemptRow(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	put(t, filepath.Join(dir, "runs", "cycle-2", "phase-timing.json"),
		`[{"phase":"scout","duration_ms":1000,"boot_ms":0,"verdict":"PASS","cost_usd":0,"attempt_count":0}]`)
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, path)
	if got := find(rows, "BB1", "cycle-2"); len(got) != 1 || got[0].State != StateMissing {
		t.Fatalf("BB1 of cycle-2 = %v, want one missing row", got)
	}
	for _, r := range find(rows, "BB2", "cycle-2") {
		if r.SLI == "attempt_count" {
			t.Fatalf("BB2 holds an attempt_count row for a zero count: %v", r)
		}
	}
}

func TestWrite_TheShipSpanIsNotAPhaseRowOfBB2(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range find(readRows(t, path), "BB2", "cycle-1") {
		if r.Phase == "ship" {
			t.Fatalf("BB2 holds the ship span: %v", r)
		}
	}
}

func TestWrite_AClosedWaveHoldsItsLastSampleOnlyUntilItsEnd(t *testing.T) {
	t.Parallel()
	dir := fixtureWave(t)
	put(t, filepath.Join(dir, "signals.ndjson"),
		fmt.Sprintf(`{"ts":%q,"pid":41,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"2","target":"4"}}`+"\n", stamp(0))+
			fmt.Sprintf(`{"ts":%q,"pid":41,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"4","target":"4"}}`+"\n", stamp(time.Hour)))
	path, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := find(readRows(t, path), "BB12", "")
	if len(got) != 1 || got[0].N != 2 || got[0].Value != 0.75 {
		t.Fatalf("BB12 = %v, want 0.75 over the two hours of the wave", got)
	}
}
