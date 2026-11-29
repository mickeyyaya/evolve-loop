package counterbudget

import (
	"errors"
	"testing"
)

func TestAPICover_NamesEveryExportedSymbol(t *testing.T) {
	t.Parallel()
	path := writeRecord(t, `{"recorded": 1}`)
	if got, err := Read(path); err != nil || got != 1 {
		t.Fatalf("Read = (%d, %v), want (1, nil)", got, err)
	}
	if err := Check(path, 1); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if err := Check(path, 2); !errors.Is(err, ErrAboveRecord) {
		t.Fatalf("Check above = %v, want ErrAboveRecord", err)
	}
	if _, err := Read(path + ".absent"); !errors.Is(err, ErrRecordAbsent) {
		t.Fatalf("Read absent = %v, want ErrRecordAbsent", err)
	}
	if err := Check(t.TempDir(), 0); !errors.Is(err, ErrRecordInvalid) {
		t.Fatalf("Check dir = %v, want ErrRecordInvalid", err)
	}
}
