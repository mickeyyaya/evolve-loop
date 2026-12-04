package latledger

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

var recordedAt = time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)

func seq(from, to float64) []float64 {
	out := make([]float64, 0, int(to-from)+1)
	for v := from; v <= to; v++ {
		out = append(out, v)
	}
	return out
}

func specOf(method string) Spec {
	return Spec{ID: "t2a", Kind: "landing", Layer: "L2", Segment: "ship", Method: method, Wave: 195, BaselineWaves: []int{193, 194}, AfterWaves: []int{196}, Hub: "/hub", Now: recordedAt, NoiseFloor: latverdict.DefaultNoiseFloor}
}

func TestChangeLedger_TheNoiseFloorIsTheCallersAndIsStamped(t *testing.T) {
	t.Parallel()
	spec := specOf("wave")
	spec.NoiseFloor = 0.5
	row := NewRow(spec, seq(100, 119), seq(50, 69))
	if row.Verdict != latverdict.Same || row.Test.NoiseFloor != 0.5 {
		t.Errorf("verdict %s floor %v, want SAME under a floor of 0.5 and the floor stamped", row.Verdict, row.Test.NoiseFloor)
	}
	spec.NoiseFloor = 0.01
	if row := NewRow(spec, seq(100, 119), seq(50, 69)); row.Verdict != latverdict.Different || row.Test.NoiseFloor != 0.01 {
		t.Errorf("verdict %s floor %v, want DIFFERENT under a floor of 0.01", row.Verdict, row.Test.NoiseFloor)
	}
}

func TestChangeLedger_AChangeWithNoRowIsNotMeasured(t *testing.T) {
	t.Parallel()
	if got := StatusOf(nil, "t2a"); got != latverdict.NotMeasured {
		t.Errorf("status of a change with no row = %q, want %q", got, latverdict.NotMeasured)
	}
	other := []Row{{ID: "t4d", Verdict: latverdict.Different, DeltaPct: -20}}
	if got := StatusOf(other, "t2a"); got != latverdict.NotMeasured {
		t.Errorf("status with only another change's row = %q, want %q", got, latverdict.NotMeasured)
	}
	if Gained(other, "t2a") {
		t.Error("a change with no row is never a gain")
	}
	if _, ok := Latest(other, "t2a"); ok {
		t.Error("Latest found a row for a change with none")
	}
}

func TestChangeLedger_ARowWithNoSamplesIsNotMeasured(t *testing.T) {
	t.Parallel()
	for name, sides := range map[string][2][]float64{
		"no baseline": {nil, seq(1, 10)},
		"no after":    {seq(1, 10), nil},
	} {
		row := NewRow(specOf("wave"), sides[0], sides[1])
		if row.Verdict != latverdict.NotMeasured || row.DeltaS != 0 || row.DeltaPct != 0 || row.Gain() || row.Loss() {
			t.Errorf("%s: row = %+v, want not measured with no delta", name, row)
		}
	}
}

func TestChangeLedger_OnlyDifferentIsAGain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		verdict  latverdict.Verdict
		deltaPct float64
		gain     bool
		loss     bool
	}{
		{latverdict.Different, -15.7, true, false},
		{latverdict.Different, 15.7, false, true},
		{latverdict.Same, -15.7, false, false},
		{latverdict.Unknown, -15.7, false, false},
		{latverdict.NTooSmall, -15.7, false, false},
		{latverdict.NotMeasured, -15.7, false, false},
		{latverdict.Different, 0, false, false},
	}
	for _, c := range cases {
		row := Row{ID: "t2a", Verdict: c.verdict, DeltaPct: c.deltaPct}
		if row.Gain() != c.gain || row.Loss() != c.loss {
			t.Errorf("%s at %v%%: gain %v loss %v, want %v and %v", c.verdict, c.deltaPct, row.Gain(), row.Loss(), c.gain, c.loss)
		}
		if got := Gained([]Row{row}, "t2a"); got != c.gain {
			t.Errorf("%s at %v%%: Gained = %v, want %v", c.verdict, c.deltaPct, got, c.gain)
		}
	}
}

func TestChangeLedger_TheLatestRowOfAChangeSpeaksForIt(t *testing.T) {
	t.Parallel()
	rows := []Row{
		{ID: "t2a", Verdict: latverdict.Unknown},
		{ID: "t4d", Verdict: latverdict.Same},
		{ID: "t2a", Verdict: latverdict.Different, DeltaPct: -10},
	}
	if got := StatusOf(rows, "t2a"); got != latverdict.Different || !Gained(rows, "t2a") {
		t.Errorf("status = %q gained %v, want DIFFERENT and a gain", got, Gained(rows, "t2a"))
	}
	if got := StatusOf(rows, "t4d"); got != latverdict.Same {
		t.Errorf("status = %q, want SAME", got)
	}
}

func TestChangeLedger_NewRowComputesTheRowFromTheSamples(t *testing.T) {
	t.Parallel()
	row := NewRow(specOf("wave"), seq(100, 119), seq(50, 69))
	if row.Verdict != latverdict.Different || !row.Gain() {
		t.Fatalf("row = %+v, want a DIFFERENT gain", row)
	}
	if row.ID != "t2a" || row.Kind != "landing" || row.Wave != 195 || row.Layer != "L2" || row.Segment != "ship" || row.Method != "wave" || row.Hub != "/hub" || !row.RecordedAt.Equal(recordedAt) {
		t.Errorf("identity fields = %+v", row)
	}
	if row.Baseline.N != 20 || row.Baseline.P50 != 109.5 || !reflect.DeepEqual(row.Baseline.Waves, []int{193, 194}) || len(row.Baseline.Samples) != 20 {
		t.Errorf("baseline = %+v", row.Baseline)
	}
	if row.After.N != 20 || row.After.P50 != 59.5 || !reflect.DeepEqual(row.After.Waves, []int{196}) {
		t.Errorf("after = %+v", row.After)
	}
	if row.DeltaS != -50 || row.DeltaPct > -45.6 || row.DeltaPct < -45.7 {
		t.Errorf("delta = %v s, %v %%, want -50 s and -45.66 %%", row.DeltaS, row.DeltaPct)
	}
	if row.Test.PMW <= 0 || row.Test.PMW > latverdict.DifferentP || row.Test.PKS <= 0 || row.Test.NoiseFloor != latverdict.DefaultNoiseFloor {
		t.Errorf("test = %+v", row.Test)
	}
}

func TestChangeLedger_ASmallSampleIsUnknownNotNTooSmall(t *testing.T) {
	t.Parallel()
	row := NewRow(specOf("wave"), seq(100, 105), seq(50, 69))
	if row.Verdict != latverdict.Unknown || row.Gain() {
		t.Errorf("row = %+v, want UNKNOWN, no gain: the ledger knows four verdicts", row)
	}
}

func TestChangeLedger_AShadowRowStaysUnknownUntilAMeasuredMethodConfirmsIt(t *testing.T) {
	t.Parallel()
	row := NewRow(specOf(MethodShadow), seq(100, 119), seq(50, 69))
	if row.Verdict != latverdict.Unknown || row.Gain() {
		t.Errorf("row = %+v, want UNKNOWN: a shadow time is a prediction", row)
	}
	if row.DeltaS != -50 {
		t.Errorf("the shadow row keeps its measured delta, got %v", row.DeltaS)
	}
	none := NewRow(specOf(MethodShadow), nil, nil)
	if none.Verdict != latverdict.NotMeasured {
		t.Errorf("a shadow row with no data = %q, want not measured", none.Verdict)
	}
}

func TestStore_AppendsRowsInOrderAndListsThem(t *testing.T) {
	t.Parallel()
	store := Store{Path: filepath.Join(t.TempDir(), "latency", "changes.ndjson")}
	first := NewRow(specOf("wave"), seq(100, 119), seq(50, 69))
	second := Row{ID: "t4d", Verdict: latverdict.NotMeasured, RecordedAt: recordedAt}
	for _, r := range []Row{first, second} {
		if err := store.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "t2a" || got[1].ID != "t4d" || !reflect.DeepEqual(got[0].Baseline.Samples, first.Baseline.Samples) {
		t.Errorf("rows = %+v", got)
	}
}

func TestStore_AMissingFileIsAnEmptyLedger(t *testing.T) {
	t.Parallel()
	rows, err := Store{Path: filepath.Join(t.TempDir(), "none.ndjson")}.List()
	if err != nil || len(rows) != 0 {
		t.Errorf("rows %v err %v, want an empty ledger", rows, err)
	}
}

func TestStore_ABadLineIsNamedByItsNumber(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "changes.ndjson")
	if err := os.WriteFile(path, []byte(`{"id":"a"}`+"\n"+`{broken`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := Store{Path: path}.List()
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) || rows != nil {
		t.Errorf("rows %v err %v, want the JSON syntax error of the bad line and no rows", rows, err)
	}
}

func TestStore_AnUnreadablePathIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := (Store{Path: t.TempDir()}).List(); err == nil {
		t.Error("want an error when the ledger path is a directory")
	}
}

func TestStore_AppendFailsWhenTheDirectoryCannotBeMade(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (Store{Path: filepath.Join(file, "sub", "changes.ndjson")}).Append(Row{ID: "a"}); err == nil {
		t.Error("want an error when a parent of the ledger is a file")
	}
	if err := (Store{Path: t.TempDir()}).Append(Row{ID: "a"}); err == nil {
		t.Error("want an error when the ledger path is a directory")
	}
}

func TestStore_ARowThatCannotBeEncodedIsRefusedBeforeTheFileIsTouched(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "changes.ndjson")
	err := Store{Path: path}.Append(Row{ID: "a", DeltaS: math.NaN()})
	var unsupported *json.UnsupportedValueError
	if !errors.As(err, &unsupported) {
		t.Errorf("err = %v, want the JSON refusal of the value", err)
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Error("the ledger file exists after a refused row")
	}
}

func TestMethods_AreTheFourOfTheSpec(t *testing.T) {
	t.Parallel()
	if !reflect.DeepEqual(Methods, []string{"wave", "ab", "switchback", "shadow"}) {
		t.Errorf("methods = %v", Methods)
	}
}
