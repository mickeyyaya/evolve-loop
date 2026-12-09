package cyclestate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
)

const (
	OutcomeParked = "PARKED"
	ParkFileName  = "park.json"
	ParkFreshness = 10 * time.Minute
)

type ParkRecord struct {
	Cycle    int    `json:"cycle"`
	Phase    string `json:"phase"`
	Outcome  string `json:"outcome"`
	Reason   string `json:"reason"`
	OwnerPID int    `json:"owner_pid"`
	ParkedAt string `json:"parked_at"`
}

func WriteParkRecord(runDir string, r ParkRecord) error {
	r.Outcome = OutcomeParked
	if r.ParkedAt == "" {
		r.ParkedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if err := atomicwrite.JSON(filepath.Join(runDir, ParkFileName), r); err != nil {
		return fmt.Errorf("cyclestate: write park record: %w", err)
	}
	return nil
}

func ClearParkRecord(runDir string) error {
	if err := os.Remove(filepath.Join(runDir, ParkFileName)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cyclestate: clear park record: %w", err)
	}
	return nil
}

func ParkedOwner(runsDir string, pid int) bool {
	entries, err := os.ReadDir(runsDir)
	if err != nil || pid <= 0 {
		return false
	}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(runsDir, e.Name(), ParkFileName))
		if err != nil {
			continue
		}
		var r ParkRecord
		if json.Unmarshal(raw, &r) == nil && r.OwnerPID == pid && r.Outcome == OutcomeParked && parkFresh(r.ParkedAt) {
			return true
		}
	}
	return false
}

func parkFresh(parkedAt string) bool {
	at, err := time.Parse(time.RFC3339, parkedAt)
	return err == nil && time.Since(at) <= ParkFreshness
}
