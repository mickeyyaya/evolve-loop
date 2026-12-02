package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
)

func ExperimentStampFromWorkspace(workspace string) ([]cyclestate.ExperimentArm, string) {
	if workspace == "" {
		return nil, ""
	}
	path := filepath.Join(workspace, RunStateFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ""
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[core] WARN experiment stamp: read %s: %v (the row is written without arms and config_hash)\n", path, err)
		return nil, ""
	}
	var record CycleState
	if err := json.Unmarshal(raw, &record); err != nil {
		fmt.Fprintf(os.Stderr, "[core] WARN experiment stamp: parse %s: %v (the row is written without arms and config_hash)\n", path, err)
		return nil, ""
	}
	return record.Experiments, record.ConfigHash
}
