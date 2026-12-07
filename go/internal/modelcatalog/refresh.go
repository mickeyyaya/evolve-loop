package modelcatalog

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var CanonicalTiers = []string{"fast", "balanced", "deep", "top"}

type CLISnapshot struct {
	CLI            string
	Ready          bool
	TierModels     map[string]string
	Available      []string
	Efforts        []string
	Source         string
	CandidatesHash string
	FallbackReason string
}

func BuildFromSnapshots(snaps []CLISnapshot, fetchedAt time.Time) Catalog {
	cat := Catalog{FetchedAt: fetchedAt, CLIs: make(map[string]CLIEntry)}
	for _, s := range snaps {
		if !s.Ready || s.CLI == "" {
			continue
		}
		tiers := make(map[string]string)
		for _, tier := range CanonicalTiers {
			if model := s.TierModels[tier]; model != "" {
				tiers[tier] = model
			}
		}
		if len(tiers) == 0 {
			continue
		}
		source := s.Source
		if source == "" {
			source = SourceDetect
		}
		cat.CLIs[s.CLI] = CLIEntry{
			TierModels: tiers, Available: s.Available, Efforts: s.Efforts,
			Source: source, CandidatesHash: s.CandidatesHash, FallbackReason: s.FallbackReason,
		}
	}
	return cat
}

var modelGenerationPattern = regexp.MustCompile(`(?i)^([a-z]+)\D*?(\d+(?:\.\d+)?)`)

func parseModelGeneration(model string) (family string, version float64, ok bool) {
	match := modelGenerationPattern.FindStringSubmatch(strings.TrimSpace(model))
	if match == nil {
		return "", 0, false
	}
	v, err := strconv.ParseFloat(match[2], 64)
	if err != nil {
		return "", 0, false
	}
	return strings.ToLower(match[1]), v, true
}

func newestGenerationByFamily(tierModels map[string]string) map[string]float64 {
	newest := make(map[string]float64)
	for _, model := range tierModels {
		fam, ver, ok := parseModelGeneration(model)
		if !ok {
			continue
		}
		if ver > newest[fam] {
			newest[fam] = ver
		}
	}
	return newest
}

func filterFallbacksByGeneration(chains map[string][]string, tierModels map[string]string) map[string][]string {
	if len(chains) == 0 {
		return nil
	}
	newest := newestGenerationByFamily(tierModels)
	filtered := make(map[string][]string, len(chains))
	for tier, chain := range chains {
		var kept []string
		for _, model := range chain {
			if fam, ver, ok := parseModelGeneration(model); ok {
				if cur, exists := newest[fam]; exists && ver < cur {
					continue
				}
			}
			kept = append(kept, model)
		}
		if len(kept) > 0 {
			filtered[tier] = kept
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func MergeFallbacks(prior, next Catalog) Catalog {
	merged := next
	merged.CLIs = make(map[string]CLIEntry, len(next.CLIs))
	for name, entry := range next.CLIs {
		chains := entry.TierFallbacks
		if len(chains) == 0 {
			chains = prior.CLIs[name].TierFallbacks
		}
		entry.TierFallbacks = filterFallbacksByGeneration(chains, entry.TierModels)
		merged.CLIs[name] = entry
	}
	return merged
}

func KeepLivePicks(prior, next Catalog) (Catalog, []string) {
	merged := next
	merged.CLIs = make(map[string]CLIEntry, len(next.CLIs))
	var kept []string
	for name, entry := range next.CLIs {
		if old, ok := prior.CLIs[name]; ok && entry.Source != SourceLive && old.Source == SourceLive {
			entry = old
			kept = append(kept, name)
		}
		merged.CLIs[name] = entry
	}
	slices.Sort(kept)
	return merged, kept
}
