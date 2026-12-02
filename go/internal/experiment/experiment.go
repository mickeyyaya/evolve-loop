// Package experiment gives each unit its arm of each live experiment and resolves the policy of the unit.
// See docs/architecture/packages/internal-experiment.md.
package experiment

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var ErrNoAllocation = errors.New("the experiment has no usable allocation")

const unitIntervalBits = 53

var marshalJSON = json.Marshal

type Resolution struct {
	Arms       []cyclestate.ExperimentArm
	Policy     policy.Policy
	ConfigHash string
}

func unitInterval(experimentID, unitID string) float64 {
	sum := sha256.Sum256([]byte(experimentID + "\x00" + unitID))
	return float64(binary.BigEndian.Uint64(sum[:8])>>(64-unitIntervalBits)) / (1 << unitIntervalBits)
}

func assignIndex(row policy.Experiment, unitID string) (int, error) {
	cumulative := make([]int, len(row.Allocation))
	total := 0
	for i, weight := range row.Allocation {
		total += weight
		cumulative[i] = total
	}
	if total <= 0 || len(row.Allocation) != len(row.Variants) {
		return 0, fmt.Errorf("%w: %q has %d weights for %d variants and a total of %d", ErrNoAllocation, row.ID, len(row.Allocation), len(row.Variants), total)
	}
	bucket := int(unitInterval(row.ID, unitID) * float64(total))
	return sort.SearchInts(cumulative, bucket+1), nil
}

func Assign(row policy.Experiment, unitID string) (string, error) {
	index, err := assignIndex(row, unitID)
	if err != nil {
		return "", err
	}
	return row.Variants[index].Name, nil
}

func actsOn(row policy.Experiment, unit string) bool {
	return row.Unit == unit && row.Design != policy.DesignDuet
}

func Resolve(base policy.Policy, unit, unitID string) (Resolution, error) {
	resolved := base
	resolved.Experiments = nil
	var arms []cyclestate.ExperimentArm
	var overlays []map[string]any
	for _, row := range base.Experiments {
		if !actsOn(row, unit) {
			continue
		}
		index, err := assignIndex(row, unitID)
		if err != nil {
			return Resolution{}, err
		}
		arms = append(arms, cyclestate.ExperimentArm{Experiment: row.ID, Arm: row.Variants[index].Name})
		overlays = append(overlays, row.Variants[index].Policy)
	}
	if len(overlays) > 0 {
		var err error
		if resolved, err = overlay(resolved, overlays); err != nil {
			return Resolution{}, err
		}
	}
	hash, err := ConfigHash(resolved)
	if err != nil {
		return Resolution{}, err
	}
	return Resolution{Arms: arms, Policy: resolved, ConfigHash: hash}, nil
}

func overlay(p policy.Policy, overlays []map[string]any) (policy.Policy, error) {
	doc, err := toDocument(p)
	if err != nil {
		return policy.Policy{}, err
	}
	for _, values := range overlays {
		for _, key := range slices.Sorted(maps.Keys(values)) {
			setPath(doc, strings.Split(key, "."), deepCopy(values[key]))
		}
	}
	raw, err := marshalJSON(doc)
	if err != nil {
		return policy.Policy{}, fmt.Errorf("experiment: marshal the overlaid policy: %w", err)
	}
	out, err := policy.Parse(raw)
	if err != nil {
		return policy.Policy{}, fmt.Errorf("experiment: a variant value does not fit its policy key: %w", err)
	}
	return out, nil
}

func deepCopy(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = deepCopy(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = deepCopy(item)
		}
		return out
	default:
		return value
	}
}

func setPath(doc map[string]any, path []string, value any) {
	head := path[0]
	if len(path) == 1 {
		doc[head] = value
		return
	}
	child, ok := doc[head].(map[string]any)
	if !ok {
		child = map[string]any{}
		doc[head] = child
	}
	setPath(child, path[1:], value)
}

func toDocument(p policy.Policy) (map[string]any, error) {
	raw, err := marshalJSON(p)
	if err != nil {
		return nil, fmt.Errorf("experiment: marshal the policy: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("experiment: read the policy back: %w", err)
	}
	return doc, nil
}

func ConfigHash(p policy.Policy) (string, error) {
	doc, err := toDocument(p)
	if err != nil {
		return "", err
	}
	canonical, err := marshalJSON(doc)
	if err != nil {
		return "", fmt.Errorf("experiment: marshal the canonical policy: %w", err)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}
