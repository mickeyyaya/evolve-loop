package clilint

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

const BaselineRel = "go/.cli-lint-baseline.json"

type baselineFile struct {
	Entries []Entry `json:"entries"`
}

func parseBaseline(data []byte) ([]Entry, error) {
	var f baselineFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("clilint: the baseline is not valid JSON: %w", err)
	}
	return f.Entries, nil
}

func LoadBaseline(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clilint: read the baseline: %w", err)
	}
	return parseBaseline(data)
}
