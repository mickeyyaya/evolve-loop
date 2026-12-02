package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
)

type ExperimentStamp struct {
	Arms           []cyclestate.ExperimentArm
	ConfigHash     string
	HarnessVersion string
}

func ExperimentStampFromWorkspace(workspace string) ExperimentStamp {
	if workspace == "" {
		return ExperimentStamp{}
	}
	path := filepath.Join(workspace, RunStateFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ExperimentStamp{}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[core] WARN experiment stamp: read %s: %v (the row is written without arms, config_hash and harness_version)\n", path, err)
		return ExperimentStamp{}
	}
	var record CycleState
	if err := json.Unmarshal(raw, &record); err != nil {
		fmt.Fprintf(os.Stderr, "[core] WARN experiment stamp: parse %s: %v (the row is written without arms, config_hash and harness_version)\n", path, err)
		return ExperimentStamp{}
	}
	return ExperimentStamp{Arms: record.Experiments, ConfigHash: record.ConfigHash, HarnessVersion: record.HarnessVersion}
}
