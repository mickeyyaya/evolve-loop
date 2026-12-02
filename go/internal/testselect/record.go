package testselect

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	ArtifactName = "test-selection-shadow.ndjson"

	ScopeFull    = "full"
	ScopeScoped  = "scoped"
	ScopeSkipped = "skipped"
)

type Record struct {
	Stage       string         `json:"stage"`
	Cycle       int            `json:"cycle"`
	AuditedBase string         `json:"audited_base,omitempty"`
	Scope       string         `json:"scope"`
	Whole       bool           `json:"whole,omitempty"`
	Cause       string         `json:"cause,omitempty"`
	Packages    []Package      `json:"packages,omitempty"`
	Counts      map[string]int `json:"counts,omitempty"`
	Unlisted    []string       `json:"unlisted,omitempty"`
	ClosureGap  []string       `json:"closure_gap,omitempty"`
	Escapes     []Escape       `json:"escapes,omitempty"`
	Unnamed     bool           `json:"unnamed,omitempty"`
	TailCut     bool           `json:"tail_cut,omitempty"`
	Degraded    string         `json:"degraded,omitempty"`
}

func Append(plane string, r Record) (string, error) {
	if plane == "" {
		return "", errors.New("testselect: no plane to record under")
	}
	if err := os.MkdirAll(plane, 0o755); err != nil {
		return "", err
	}
	file := filepath.Join(plane, ArtifactName)
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	return file, errors.Join(json.NewEncoder(f).Encode(r), f.Close())
}
