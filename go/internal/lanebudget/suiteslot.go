package lanebudget

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

const SuiteSlotFile = "console-suite-slot.json"

const claimAttempts = 3

var errSlotContended = errors.New("console suite slot: contended by concurrent reclaims")

type suiteSlot struct {
	PID int `json:"pid"`
}

func ClaimSuiteSlot(path string, pid int) (holder int, release func(), err error) {
	for range claimAttempts {
		linkErr := linkSlot(path, pid)
		if linkErr == nil {
			return 0, func() { releaseSlot(path, pid) }, nil
		}
		if !errors.Is(linkErr, fs.ErrExist) {
			return 0, nil, linkErr
		}
		if held := readSlotPID(path); held > 0 && processAlive(held) {
			return held, nil, nil
		}
		if rmErr := os.Remove(path); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			return 0, nil, rmErr
		}
	}
	return 0, nil, errSlotContended
}

var linkSlot = linkSlotFile

func linkSlotFile(path string, pid int) error {
	raw := fmt.Appendf(nil, `{"pid":%d}`, pid)
	tmp := path + "." + strconv.Itoa(pid) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp) }()
	return os.Link(tmp, path)
}

func readSlotPID(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var slot suiteSlot
	if json.Unmarshal(raw, &slot) != nil {
		return 0
	}
	return slot.PID
}

func releaseSlot(path string, pid int) {
	if readSlotPID(path) == pid {
		_ = os.Remove(path)
	}
}

func SuiteSlotPath(evolveDir string) string { return filepath.Join(evolveDir, SuiteSlotFile) }
