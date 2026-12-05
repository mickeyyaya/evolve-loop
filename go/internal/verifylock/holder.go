package verifylock

import (
	"encoding/json"
	"io"
	"os"
	"time"
)

type holderRecord struct {
	PID       int       `json:"pid"`
	Source    string    `json:"source"`
	Cycle     int       `json:"cycle"`
	StartedAt time.Time `json:"started_at"`
	Caller    string    `json:"caller,omitempty"`
	Tree      string    `json:"tree,omitempty"`
}

var writeHolderRecord func(*os.File, Claim) error = recordHolder

func recordHolder(lock *os.File, claim Claim) error {
	if err := lock.Truncate(0); err != nil {
		return err
	}
	return encodeHolder(lock, claim)
}

func encodeHolder(w io.Writer, claim Claim) error {
	return json.NewEncoder(w).Encode(holderRecord{PID: os.Getpid(), Source: claim.Source, Cycle: claim.Cycle, StartedAt: time.Now().UTC(), Caller: claim.Caller, Tree: claim.Tree})
}

func readHolder(lockPath string) (holderRecord, bool) {
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return holderRecord{}, false
	}
	var rec holderRecord
	if json.Unmarshal(raw, &rec) != nil || rec.PID <= 0 {
		return holderRecord{}, false
	}
	return rec, true
}
