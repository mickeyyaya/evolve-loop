# Build Explanation — Cycle 2878

## Build Binding
- Cycle: 2878
- Base SHA: 9465459a7f18469301d4f0485e0f28576e2710ee

## Summary
The driver, binary and interactive-driver tables of `llmroute` now come from the embedded bridge manifests. The picker and effort tables of `modelquery` are registries of format ids. Each manifest names its ids in `parsers.picker` and `parsers.effort`.

## Rationale
`llmroute` cannot import `bridge`, because `bridge` imports `llmroute`. A new leaf package, `bridge/manifests`, embeds the manifest files and reads the driver table from them. `bridge` keeps its own embed of the same files, because `bridge/manifest.go` is a protected path. Both packages use it, so each fact has one source. The picker table was keyed by family name, so a new family needed a Go change. The registry is keyed by format id, and the manifest of the family picks the id.

## Changed Areas
- `go/internal/bridge/manifests/manifests.go` — new leaf package: the embedded files, `Binaries` and `InteractiveDrivers`.
- `go/internal/bridge/manifests/manifests_test.go` — pins the nine drivers, the five families and a missing manifest.
- `go/internal/bridge/manifests/apicover_named_test.go` — names each export of the new package.
- `go/.apicover-enforce` — enrolls the new package in the repo-wide export gate.
- `go/internal/bridge/manifests/claude-tmux.json` — declares `parsers.picker` and `parsers.effort`.
- `go/internal/bridge/manifests/codex-tmux.json` — declares `parsers.picker`.
- `go/internal/bridge/manifests/agy-tmux.json` — declares `parsers.picker` and `parsers.effort`.
- `go/internal/bridge/manifests/agy-claude-tmux.json` — sets both new parsers to `null`, because it shares the `agy` binary and has no `agy-claude` binary to run.
- `go/internal/bridge/resolve.go` — takes the tmux suffix from `manifests.TmuxSuffix`.
- `go/internal/bridge/manifest_formats.go` — registers the `picker` and `effort` parser kinds for validation.
- `go/internal/bridge/picker_parsers.go` — new: `PickerParsers` and `EffortListers` build the maps of each family from the manifests.
- `go/internal/bridge/picker_parsers_test.go` — tests the builders, the shipped manifests and the validation.
- `go/internal/llmroute/llmroute.go` — removes both family tables; `Binary`, `Family` and `DefaultDriverForFamily` read the manifest table.
- `go/internal/llmroute/chain_shared.go` — `KnownDriver` and `Drivers` read the manifest table.
- `go/internal/llmroute/agy_claude_family_test.go` — the two tests read the manifest table instead of the removed map.
- `go/internal/modelquery/picker.go` — the table is keyed by format id; `PickerFormat` looks an id up.
- `go/internal/modelquery/recipe.go` — `RecipeLister` uses `Parsers` only.
- `go/internal/modelquery/effort.go` — `DefaultEffortListers` becomes the `EffortFormat` registry.
- `go/internal/modelquery/picker_test.go` — tests `PickerFormat`, so it has 100% coverage.
- `go/internal/modelquery/recipe_test.go` — the lister takes its parsers; a lister with none lists nothing.
- `go/internal/modelquery/effort_test.go` — tests `EffortFormat` in place of the family registry.
- `go/internal/modelquery/effort_live_test.go` — builds its lister map from the format.
- `go/cmd/evolve/driver_set.go` — the composition root builds the picker parsers from the manifests.
- `go/cmd/evolve/cmd_models_live.go` — the live refresh takes its effort listers from the manifests.
- `go/cmd/evolve/process_env_wiring_test.go` — reads the agy effort lister from the manifests.
- `docs/architecture/llm-isolation.md` — section 11.1 describes the manifest tables and the new format ids.
- `docs/architecture/packages/internal-llmroute.md` — the note names the manifest table, not the removed maps.
- `docs/architecture/packages/internal-modelquery.md` — the note names the format registries.
- `docs/architecture/packages/internal-bridge-manifests.md` — new note for the leaf package.

## Design Decisions
`llmroute` registers no table at start-up. Injection by `bridge` leaves the `llmroute` unit tests with an empty table. The embedded read keeps them standalone.

Rejected: a second embed in `llmroute`, which cannot reach the manifest directory. Also rejected: a full merge of `base` in the leaf, because one step of `base` gives the binary.

## Verification
The ACS predicates `TestC2878_001` to `TestC2878_011` pass. The unit tests of `manifests`, `llmroute`, `modelquery` and `bridge` cover the changed functions. The failures of `bridge` and `cmd/evolve` that the base commit already has are listed in `build-report.md`.

## Compatibility
`Drivers`, `Binary`, `Family` and `DefaultDriverForFamily` return the same values (`TestC2878_001`). The live agy and claude effort listers and the three pickers behave as before. `agy-claude` has no picker or effort lister, as before.

## Limitations
A manifest that the operator installs in the manifest directory does not enter the `llmroute` table. Acceptance 1 (the guard test) is deferred to the console, because `go/internal/guards/` is protected.
