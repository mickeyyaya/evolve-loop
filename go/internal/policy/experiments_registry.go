package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
)

const ExperimentRegistryFile = "experiments-registry.json"

func registryPath(policyPath string) string {
	return filepath.Join(filepath.Dir(policyPath), ExperimentRegistryFile)
}

func analysisHashes(rows []Experiment) (map[string]string, error) {
	hashes := make(map[string]string, len(rows))
	for _, row := range rows {
		raw, err := json.Marshal(row.analysisFields())
		if err != nil {
			return nil, fmt.Errorf("policy: analysis fields of %q: %w", row.ID, err)
		}
		sum := sha256.Sum256(raw)
		hashes[row.ID] = hex.EncodeToString(sum[:])
	}
	return hashes, nil
}

func readExperimentRegistry(policyPath string) (map[string]string, error) {
	path := registryPath(policyPath)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %w", ErrExperimentRegistry, path, err)
	}
	var registry map[string]string
	if err := json.Unmarshal(raw, &registry); err != nil {
		return nil, fmt.Errorf("%w: parse %s: %w", ErrExperimentRegistry, path, err)
	}
	return registry, nil
}

type FrozenRowError struct {
	ID     string
	Fields []string
}

func (e *FrozenRowError) Error() string {
	return fmt.Sprintf("%v: %q changed one of %s; restore the row (a registration ends only by an explicit end, which slice P2d adds)", ErrAnalysisFrozen, e.ID, strings.Join(e.Fields, ", "))
}

func (e *FrozenRowError) Unwrap() error { return ErrAnalysisFrozen }

func frozenRow(registry, hashes map[string]string) error {
	for id, hash := range hashes {
		if frozen, ok := registry[id]; ok && frozen != hash {
			return &FrozenRowError{ID: id, Fields: analysisFieldNames()}
		}
	}
	return nil
}

func checkExperimentsFrozen(policyPath string, rows []Experiment) error {
	if len(rows) == 0 {
		return nil
	}
	registry, err := readExperimentRegistry(policyPath)
	if err != nil {
		return err
	}
	hashes, err := analysisHashes(rows)
	if err != nil {
		return err
	}
	return frozenRow(registry, hashes)
}

func RegisterExperiments(policyPath string, rows []Experiment) error {
	release, err := flock.PathLock(registryPath(policyPath))
	if err != nil {
		return fmt.Errorf("%w: lock %s: %w", ErrExperimentRegistry, registryPath(policyPath), err)
	}
	defer release()
	registry, err := readExperimentRegistry(policyPath)
	if err != nil {
		return err
	}
	hashes, err := analysisHashes(rows)
	if err != nil {
		return err
	}
	if err := frozenRow(registry, hashes); err != nil {
		return err
	}
	merged := make(map[string]string, len(registry)+len(hashes))
	maps.Copy(merged, registry)
	maps.Copy(merged, hashes)
	if len(merged) == len(registry) {
		return nil
	}
	if err := atomicwrite.JSON(registryPath(policyPath), merged); err != nil {
		return fmt.Errorf("%w: write %s: %w", ErrExperimentRegistry, registryPath(policyPath), err)
	}
	return nil
}
