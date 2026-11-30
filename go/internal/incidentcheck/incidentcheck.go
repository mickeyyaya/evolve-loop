// Package incidentcheck is the one definition of the incident check of a repository.
// See docs/architecture/packages/internal-incidentcheck.md.
package incidentcheck

import (
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

type Report struct {
	Problems map[string][]string
	Legacy   []string
}

func Repo(root string) (Report, error) {
	bundles, err := incidentbundle.CheckAll(root)
	if err != nil {
		return Report{}, err
	}
	records, err := incidentkb.CheckAll(root)
	if err != nil {
		return Report{}, err
	}
	merged := make(map[string][]string, len(bundles)+len(records.Problems))
	for id, probs := range bundles {
		merged[id] = append(merged[id], probs...)
	}
	for id, probs := range records.Problems {
		merged[id] = append(merged[id], probs...)
	}
	return Report{Problems: merged, Legacy: records.Legacy}, nil
}
