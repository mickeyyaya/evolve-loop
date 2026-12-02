package lanetime

import "testing"

func TestShare_AnEmptyWholeIsNullAndNeverZero(t *testing.T) {
	t.Parallel()
	if got := Share(0, 0); got != nil {
		t.Fatalf("Share(0, 0) = %v, want null", *got)
	}
	if got := Share(3, 0); got != nil {
		t.Fatalf("Share(3, 0) = %v, want null", *got)
	}
}

func TestShare_AKnownWholeGivesThePartOverTheWhole(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		part, whole int
		want        float64
	}{{5, 20, 0.25}, {0, 7, 0}, {7, 7, 1}} {
		got := Share(tc.part, tc.whole)
		if got == nil || *got != tc.want {
			t.Errorf("Share(%d, %d) = %v, want %v", tc.part, tc.whole, got, tc.want)
		}
	}
}
