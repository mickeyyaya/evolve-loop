package integration

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const supersededDir = "superseded"

type supersededRecord struct {
	Reason  string            `json:"reason"`
	Landing string            `json:"landing,omitempty"`
	Record  DeliverableRecord `json:"record"`
}

func supersededRecordPath(dir, branch string) string {
	return filepath.Join(dir, supersededDir, filepath.Base(BranchRecordPath(dir, branch)))
}

func WithdrawBranch(root, branch, reason, landing string) (string, error) {
	if strings.TrimSpace(branch) == "" {
		return "", errors.New("integration: branch must name a branch")
	}
	if strings.TrimSpace(reason) == "" {
		return "", errors.New("integration: reason must state why the record is withdrawn")
	}
	dir := WaveDir(root, ConsoleWave)
	livePath := BranchRecordPath(dir, branch)
	rec, err := ReadRecord(livePath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &Refusal{PR: BranchRef(branch), Branch: branch, Reason: "has no live record"}
	}
	if err != nil {
		return "", err
	}
	dest := supersededRecordPath(dir, branch)
	entry := supersededRecord{
		Reason:  reason,
		Landing: landing,
		Record:  rec,
	}
	if _, err := (recordFile{Path: dest, Kind: "superseded record", Prefix: branchRecordPrefix}).publish(entry); err != nil {
		return "", err
	}
	if err := os.Remove(livePath); err != nil {
		return "", fmt.Errorf("integration: remove the live record of %s: %w", rec.Label(), err)
	}
	return dest, nil
}
