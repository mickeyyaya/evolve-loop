//go:build acs

package cycle2826

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/modelcatalog"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	gemini4Neon       = "Gemini 4 Neon (High)"
	gemini4NeonXHigh  = "Gemini 4 Neon (XHigh)"
	gemini4HydrogenHi = "Gemini 4 Hydrogen (High)"
	gemini4HydrogenMd = "Gemini 4 Hydrogen (Medium)"
	gemini31Pro       = "Gemini 3.1 Pro (High)"
	gemini35FlashMd   = "Gemini 3.5 Flash (Medium)"
	gemini35FlashLow  = "Gemini 3.5 Flash (Low)"
)

var olderAgyChain = []string{gemini31Pro, gemini35FlashMd, gemini35FlashLow}

func agyPrimaries() map[string]string {
	return map[string]string{
		"fast":     gemini4HydrogenMd,
		"balanced": gemini4HydrogenHi,
		"deep":     gemini4Neon,
		"top":      gemini4NeonXHigh,
	}
}

func agyEntryWithChains(chains map[string][]string, primaries map[string]string) modelcatalog.Catalog {
	return modelcatalog.Catalog{
		FetchedAt: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
		CLIs: map[string]modelcatalog.CLIEntry{
			"agy": {TierModels: primaries, TierFallbacks: chains, Source: modelcatalog.SourceLive},
		},
	}
}

func reachableOlder(cat modelcatalog.Catalog, tier string) []string {
	var older []string
	for _, m := range cat.DispatchModelChain("agy", tier) {
		if strings.HasPrefix(m, "Gemini 3.") {
			older = append(older, m)
		}
	}
	return older
}

func TestC2826_001_MergeFallbacksDropsOlderGenerationFromDeepAndTop(t *testing.T) {
	prior := agyEntryWithChains(map[string][]string{
		"deep": olderAgyChain,
		"top":  olderAgyChain,
	}, agyPrimaries())
	next := agyEntryWithChains(nil, agyPrimaries())

	merged := modelcatalog.MergeFallbacks(prior, next)

	for _, tier := range []string{"deep", "top"} {
		if older := reachableOlder(merged, tier); len(older) != 0 {
			t.Errorf("agy %s still reaches older-generation models after refresh: %v", tier, older)
		}
		chain := merged.DispatchModelChain("agy", tier)
		want := agyPrimaries()[tier]
		if len(chain) != 1 || chain[0] != want {
			t.Errorf("agy %s dispatch chain = %v, want only the current primary [%s]", tier, chain, want)
		}
	}
}

func TestC2826_002_CurrentGenerationFallbacksAndOtherFamiliesSurviveInOrder(t *testing.T) {
	prior := modelcatalog.Catalog{CLIs: map[string]modelcatalog.CLIEntry{
		"agy": {
			TierModels:    agyPrimaries(),
			TierFallbacks: map[string][]string{"deep": {gemini4HydrogenHi, gemini31Pro, gemini4HydrogenMd, gemini35FlashLow}},
			Source:        modelcatalog.SourceLive,
		},
		"claude": {
			TierModels:    map[string]string{"deep": "opus", "top": "opus"},
			TierFallbacks: map[string][]string{"deep": {"opus", "sonnet"}, "top": {"opus", "sonnet"}},
			Source:        modelcatalog.SourceLive,
		},
	}}
	next := modelcatalog.Catalog{CLIs: map[string]modelcatalog.CLIEntry{
		"agy":    {TierModels: agyPrimaries(), Source: modelcatalog.SourceLive},
		"claude": {TierModels: map[string]string{"deep": "opus", "top": "opus"}, Source: modelcatalog.SourceLive},
	}}

	merged := modelcatalog.MergeFallbacks(prior, next)

	if got, want := merged.CLIs["agy"].TierFallbacks["deep"], []string{gemini4HydrogenHi, gemini4HydrogenMd}; !slices.Equal(got, want) {
		t.Errorf("agy deep fallbacks = %v, want the current-generation entries in their order %v", got, want)
	}
	for _, tier := range []string{"deep", "top"} {
		if got, want := merged.CLIs["claude"].TierFallbacks[tier], []string{"opus", "sonnet"}; !slices.Equal(got, want) {
			t.Errorf("claude %s fallbacks = %v, want unchanged %v (a current-generation smaller model stays reachable)", tier, got, want)
		}
	}
}

func TestC2826_003_RefreshCommitWritesNoOlderModelToTheCatalogFile(t *testing.T) {
	dir := t.TempDir()
	seed := agyEntryWithChains(map[string][]string{"deep": olderAgyChain, "top": olderAgyChain}, agyPrimaries())
	if err := modelcatalog.Write(dir, seed); err != nil {
		t.Fatalf("seed Write: %v", err)
	}
	fresh := agyEntryWithChains(nil, agyPrimaries())

	if _, err := modelcatalog.Commit(dir, fresh, nil); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	onDisk, err := modelcatalog.Read(dir)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	for _, tier := range []string{"deep", "top"} {
		if older := reachableOlder(onDisk, tier); len(older) != 0 {
			t.Errorf("catalog file still lets agy %s reach older models after a refresh commit: %v", tier, older)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, modelcatalog.FileName))
	if err != nil {
		t.Fatalf("read catalog file: %v", err)
	}
	for _, old := range []string{"Gemini 3.1 Pro", "Gemini 3.5 Flash"} {
		if strings.Contains(string(raw), old) {
			t.Errorf("catalog file still names %q for the deep or top seat", old)
		}
	}
}

func TestC2826_004_FullyOlderChainIsRemovedSoTheSeatWalksToTheNextFamily(t *testing.T) {
	onlyFast := map[string]string{"fast": gemini4HydrogenMd}
	prior := agyEntryWithChains(map[string][]string{"deep": olderAgyChain}, onlyFast)
	next := agyEntryWithChains(nil, onlyFast)

	merged := modelcatalog.MergeFallbacks(prior, next)

	if chain := merged.CLIs["agy"].TierFallbacks["deep"]; len(chain) != 0 {
		t.Errorf("agy deep chain = %v, want it removed when every entry is older than the family's current generation", chain)
	}
	if m, ok := merged.DispatchModel("agy", "deep"); ok {
		t.Errorf("agy deep dispatch = (%q, true), want ok=false so cli_routing walks to the next family", m)
	}
}

func TestC2826_005_FreshlyAuthoredChainIsFilteredToo(t *testing.T) {
	prior := modelcatalog.Catalog{}
	next := agyEntryWithChains(map[string][]string{
		"deep": {gemini35FlashMd, gemini4HydrogenHi},
		"top":  {gemini31Pro},
	}, agyPrimaries())

	merged := modelcatalog.MergeFallbacks(prior, next)

	if got, want := merged.CLIs["agy"].TierFallbacks["deep"], []string{gemini4HydrogenHi}; !slices.Equal(got, want) {
		t.Errorf("fresh agy deep chain = %v, want %v", got, want)
	}
	if chain := merged.CLIs["agy"].TierFallbacks["top"]; len(chain) != 0 {
		t.Errorf("fresh agy top chain = %v, want it removed", chain)
	}
}

func TestC2826_006_UnparseableAndUnrelatedFamilyEntriesAreNeverDropped(t *testing.T) {
	prior := modelcatalog.Catalog{CLIs: map[string]modelcatalog.CLIEntry{
		"claude": {
			TierModels:    map[string]string{"deep": "claude-fable-5"},
			TierFallbacks: map[string][]string{"deep": {"claude-fable-5", "sonnet", "mystery-model-x"}},
			Source:        modelcatalog.SourceLive,
		},
	}}
	next := modelcatalog.Catalog{CLIs: map[string]modelcatalog.CLIEntry{
		"claude": {TierModels: map[string]string{"deep": "claude-fable-5"}, Source: modelcatalog.SourceLive},
	}}

	merged := modelcatalog.MergeFallbacks(prior, next)

	if got, want := merged.CLIs["claude"].TierFallbacks["deep"], []string{"claude-fable-5", "sonnet", "mystery-model-x"}; !slices.Equal(got, want) {
		t.Errorf("claude deep fallbacks = %v, want %v: an entry with no generation, or of the same generation, is not older", got, want)
	}
}

type manifestFile struct {
	DefaultModel     string            `json:"default_model"`
	ModelTierMap     map[string]string `json:"model_tier_map"`
	ModelTierMapFrom string            `json:"model_tier_map_from"`
}

func readManifest(t *testing.T, dir, name string) manifestFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		t.Fatalf("read manifest %s: %v", name, err)
	}
	var m manifestFile
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse manifest %s: %v", name, err)
	}
	return m
}

func resolvedTierMap(t *testing.T, dir string, m manifestFile) map[string]string {
	t.Helper()
	if len(m.ModelTierMap) == 0 && m.ModelTierMapFrom != "" {
		return readManifest(t, dir, m.ModelTierMapFrom).ModelTierMap
	}
	return m.ModelTierMap
}

var generationPattern = regexp.MustCompile(`(?i)^([a-z]+)\D*?(\d+(?:\.\d+)?)`)

func generationOf(model string) (family string, version float64, ok bool) {
	match := generationPattern.FindStringSubmatch(strings.TrimSpace(model))
	if match == nil {
		return "", 0, false
	}
	v, err := strconv.ParseFloat(match[2], 64)
	if err != nil {
		return "", 0, false
	}
	return strings.ToLower(match[1]), v, true
}

func newestInFamily(tierMap map[string]string, family string) float64 {
	newest := 0.0
	for _, model := range tierMap {
		if f, v, ok := generationOf(model); ok && f == family && v > newest {
			newest = v
		}
	}
	return newest
}

func TestC2826_007_ManifestDefaultAndTierMapNameNoOlderModel(t *testing.T) {
	dir := filepath.Join(acsassert.RepoRoot(t), "go", "internal", "bridge", "manifests")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read manifests dir: %v", err)
	}
	compared := map[string]bool{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		m := readManifest(t, dir, name)
		tierMap := resolvedTierMap(t, dir, m)
		fam, ver, ok := generationOf(m.DefaultModel)
		if !ok {
			continue
		}
		newest := newestInFamily(tierMap, fam)
		if newest == 0 {
			continue
		}
		compared[name] = true
		if ver < newest {
			t.Errorf("%s.json default_model %q is generation %v but the resolved model_tier_map holds %s generation %v: a dispatch that falls to default_model reaches an older model",
				name, m.DefaultModel, ver, fam, newest)
		}
	}
	for _, name := range []string{"agy", "agy-tmux"} {
		if !compared[name] {
			t.Errorf("%s.json default_model must name a model of the same family as its tier map so it can be compared; none was comparable", name)
		}
	}
}

func TestC2826_008_AgyManifestTierMapHoldsNoOlderGenerationForDeepOrTop(t *testing.T) {
	dir := filepath.Join(acsassert.RepoRoot(t), "go", "internal", "bridge", "manifests")
	for _, name := range []string{"agy", "agy-tmux"} {
		tierMap := resolvedTierMap(t, dir, readManifest(t, dir, name))
		if len(tierMap) == 0 {
			t.Fatalf("%s.json resolves to no model_tier_map", name)
		}
		for _, tier := range []string{"deep", "top"} {
			model := tierMap[tier]
			fam, ver, ok := generationOf(model)
			if !ok {
				t.Errorf("%s.json %s model %q has no readable generation", name, tier, model)
				continue
			}
			if newest := newestInFamily(tierMap, fam); ver < newest {
				t.Errorf("%s.json %s model %q (generation %v) is older than %s generation %v in the same table", name, tier, model, ver, fam, newest)
			}
			if strings.Contains(strings.ToLower(model), "gemini-3") || strings.HasPrefix(model, "Gemini 3.") {
				t.Errorf("%s.json %s model %q is an older Gemini generation", name, tier, model)
			}
		}
	}
}

func TestC2826_009_CliRoutingIsUntouched(t *testing.T) {
	root := acsassert.RepoRoot(t)
	out, stderr, code, err := acsassert.SubprocessOutputIn(root, "git", "-C", root, "diff", "--name-only", "HEAD", "--", ".evolve/policy.json")
	if err != nil || code != 0 {
		t.Fatalf("git diff failed: code=%d err=%v stderr=%s", code, err, stderr)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("cli_routing lives in .evolve/policy.json and this task changes no routing; diff names: %s", out)
	}
}
