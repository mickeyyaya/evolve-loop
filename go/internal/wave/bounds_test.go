package wave

import (
	"reflect"
	"testing"
)

func TestBoundsOf_ACeilingIsTheNextFloorWheneverTheNextRecordHasOne(t *testing.T) {
	t.Parallel()
	records := []Record{{Number: 1, CycleFloor: 10}, {Number: 2, CycleFloor: 30}, {Number: 3, CycleFloor: 30}, {Number: 4, CycleFloor: 0}}
	for i, want := range []Bounds{{Floor: 10, Ceiling: 30}, {Floor: 30, Ceiling: 30}, {Floor: 30}, {}} {
		if got := BoundsOf(records, i); got != want {
			t.Errorf("BoundsOf(%d) = %+v, want %+v", i, got, want)
		}
	}
}

func TestBounds_MissingNamesEachNumberOfTheRangeThatHasNoRunDir(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		b    Bounds
		have []int
		want []int
	}{
		{"closed range with gaps inside and at the ends", Bounds{Floor: 10, Ceiling: 15}, []int{12, 13, 15}, []int{11, 14}},
		{"closed range with every run dir", Bounds{Floor: 10, Ceiling: 12}, []int{11, 12}, nil},
		{"closed range with no run dir", Bounds{Floor: 10, Ceiling: 12}, nil, []int{11, 12}},
		{"open range ends at its highest run dir", Bounds{Floor: 10}, []int{11, 13}, []int{12}},
		{"open range with no run dir", Bounds{Floor: 10}, nil, nil},
		{"run dirs outside the range are ignored", Bounds{Floor: 10, Ceiling: 12}, []int{9, 11, 12, 40}, nil},
	} {
		if got := tc.b.Missing(tc.have); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v.Missing(%v) = %v, want %v", tc.name, tc.b, tc.have, got, tc.want)
		}
	}
}

func TestBounds_HoldsTheCyclesAboveTheFloorUpToTheCeiling(t *testing.T) {
	t.Parallel()
	closed, open := Bounds{Floor: 10, Ceiling: 30}, Bounds{Floor: 10}
	for _, tc := range []struct {
		b    Bounds
		id   int
		want bool
	}{{closed, 10, false}, {closed, 11, true}, {closed, 30, true}, {closed, 31, false}, {open, 10, false}, {open, 5000, true}} {
		if got := tc.b.Holds(tc.id); got != tc.want {
			t.Errorf("%+v.Holds(%d) = %v, want %v", tc.b, tc.id, got, tc.want)
		}
	}
}
