// Package counterbudget reads a recorded counter file and checks a count against it.
// See docs/architecture/packages/internal-counterbudget.md.
package counterbudget

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

var (
	ErrRecordAbsent  = errors.New("counterbudget: recorded file absent")
	ErrRecordInvalid = errors.New("counterbudget: recorded file invalid")
	ErrAboveRecord   = errors.New("counterbudget: count above record")
)

func Read(recordedPath string) (int, error) {
	body, err := os.ReadFile(recordedPath)
	if errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("%w: %s", ErrRecordAbsent, recordedPath)
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %s: %v", ErrRecordInvalid, recordedPath, err)
	}
	var doc struct {
		Recorded *int `json:"recorded"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return 0, fmt.Errorf("%w: %s: %v", ErrRecordInvalid, recordedPath, err)
	}
	if doc.Recorded == nil {
		return 0, fmt.Errorf("%w: %s: missing recorded field", ErrRecordInvalid, recordedPath)
	}
	if *doc.Recorded < 0 {
		return 0, fmt.Errorf("%w: %s: recorded %d is negative", ErrRecordInvalid, recordedPath, *doc.Recorded)
	}
	return *doc.Recorded, nil
}

func Check(recordedPath string, got int) error {
	recorded, err := Read(recordedPath)
	if err != nil {
		return err
	}
	if got > recorded {
		return fmt.Errorf("%w: %s: got %d, recorded %d", ErrAboveRecord, recordedPath, got, recorded)
	}
	return nil
}
