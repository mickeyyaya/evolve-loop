# Build Explanation — Cycle 2826

## Build Binding
- Cycle: 2826
- Base SHA: cd93a66d05dd39993351c604d0a3e01325f06a53

## Summary
Catalog fallback merging now removes older-generation models within each family. Both agy manifests now default to a Gemini 4 model. No deep or top agy seat can reach Gemini 3.1 Pro or Gemini 3.5 Flash through catalog fallbacks or manifest defaults.

## Rationale
Filtering fallback chains against the newest generation in `tier_models` avoids a hard-coded blocklist that drifts on future model releases. Updating `default_model` in both agy manifests removes the last legacy Gemini 3.5 Flash fallback. Both `cli_routing` and `model_tier_map` stay unchanged.

## Changed Areas
- `go/internal/modelcatalog/refresh.go` — adds generation parsing and filters `tier_fallbacks` in `MergeFallbacks` against the newest family generation in `tier_models`. Empty chains drop so exhausted tiers walk to the next CLI family.
- `go/internal/bridge/manifests/agy.json` — updates `default_model` from `gemini-3.5-flash` to `Gemini 4 Hydrogen (Medium)`. A fallback to the manifest default never reaches an older generation.
- `go/internal/bridge/manifests/agy-tmux.json` — updates `default_model` from `gemini-3.5-flash` to `Gemini 4 Hydrogen (Medium)` to match the shared agy `model_tier_map`.

## Design Decisions
We rejected a static list of banned model names (`Gemini 3.1 Pro`, `Gemini 3.5 Flash`) because future model bumps require repeated code edits. Instead, `parseModelGeneration` extracts the leading family word and numeric version from each model name. It keeps unparseable or cross-family names intact and drops only entries older than the newest same-family primary. When a fallback chain becomes empty, the tier key drops so `DispatchModel` returns false and `cli_routing` walks onward.

## Verification
Unit tests in `go/internal/modelcatalog/refresh_test.go`, `internal/modelcatalog`, targeted agy tests in `internal/bridge`, and the cycle 2826 ACS suite pass. They confirm that older models drop, current and unrelated entries keep order, manifest defaults match Gemini 4, and `.evolve/policy.json` is unchanged.

## Compatibility
Existing `model_tier_map` entries, `cli_routing` rules in `.evolve/policy.json`, and non-versioned model aliases such as `opus`, `sonnet`, and `mystery-model-x` stay unchanged.

## Limitations
The generation filter assumes comparable model names begin with a family token and a numeric version. Models without that leading pattern stay preserved as non-older.
