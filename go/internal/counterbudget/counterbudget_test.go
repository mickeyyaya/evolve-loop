package counterbudget

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writeRecord(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recorded.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRead_ReturnsRecordedValue(t *testing.T) {
	t.Parallel()
	got, err := Read(writeRecord(t, `{"recorded": 7}`))
	if err != nil || got != 7 {
		t.Fatalf("Read = (%d, %v), want (7, nil)", got, err)
	}
}

func TestRead_AcceptsARecordOfZero(t *testing.T) {
	t.Parallel()
	path := writeRecord(t, `{"recorded": 0}`)
	got, err := Read(path)
	if err != nil || got != 0 {
		t.Fatalf("Read = (%d, %v), want (0, nil)", got, err)
	}
	if err := Check(path, 0); err != nil {
		t.Fatalf("Check(path, 0) = %v, want nil", err)
	}
	if err := Check(path, 1); !errors.Is(err, ErrAboveRecord) {
		t.Fatalf("Check(path, 1) err = %v, want ErrAboveRecord", err)
	}
}

func TestRead_RejectsBrokenRecords(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		path func(t *testing.T) string
		want error
	}{
		"absent":        {func(t *testing.T) string { return filepath.Join(t.TempDir(), "absent.json") }, ErrRecordAbsent},
		"bad json":      {func(t *testing.T) string { return writeRecord(t, `{`) }, ErrRecordInvalid},
		"missing field": {func(t *testing.T) string { return writeRecord(t, `{}`) }, ErrRecordInvalid},
		"negative":      {func(t *testing.T) string { return writeRecord(t, `{"recorded": -1}`) }, ErrRecordInvalid},
		"unreadable":    {func(t *testing.T) string { return t.TempDir() }, ErrRecordInvalid},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := tc.path(t)
			if _, err := Read(path); !errors.Is(err, tc.want) {
				t.Fatalf("Read err = %v, want %v", err, tc.want)
			}
			if err := Check(path, 0); !errors.Is(err, tc.want) {
				t.Fatalf("Check err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCheck_AboveFailsEqualAndBelowPass(t *testing.T) {
	t.Parallel()
	path := writeRecord(t, `{"recorded": 5}`)
	if err := Check(path, 6); !errors.Is(err, ErrAboveRecord) {
		t.Fatalf("above: err = %v, want ErrAboveRecord", err)
	}
	if err := Check(path, 5); err != nil {
		t.Fatalf("equal: %v", err)
	}
	if err := Check(path, 0); err != nil {
		t.Fatalf("below: %v", err)
	}
}

func TestCheck_ErrorNamesPathGotAndRecorded(t *testing.T) {
	t.Parallel()
	path := writeRecord(t, `{"recorded": 5}`)
	got := Check(path, 9)
	want := fmt.Errorf("%w: %s: got 9, recorded 5", ErrAboveRecord, path)
	if got == nil || got.Error() != want.Error() {
		t.Fatalf("Check err = %v, want %v", got, want)
	}
}
