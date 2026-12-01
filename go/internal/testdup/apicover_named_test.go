package testdup

import (
	"errors"
	"testing"
	"time"
)

func TestAPICover_NamesEveryExportedSymbol(t *testing.T) {
	day := time.Date(2026, time.November, 9, 0, 0, 0, 0, time.UTC)
	baseline, err := ParseBaseline(FormatBaseline(Baseline{Date: day}))
	if err != nil {
		t.Fatal(err)
	}
	report := Report{Groups: []Group{{Body: "b", Sites: []string{"p/a_test.go:a", "p/b_test.go:b"}}}}
	if err := Check(report, baseline); !errors.Is(err, ErrNewDuplicate) {
		t.Errorf("Check of two sites against an empty baseline = %v, want ErrNewDuplicate; baseline file is go/%s", err, BaselineRelPath)
	}
	if _, err := ParseBaseline(nil); !errors.Is(err, ErrBaselineFormat) {
		t.Errorf("ParseBaseline(nil) = %v, want ErrBaselineFormat", err)
	}
}
