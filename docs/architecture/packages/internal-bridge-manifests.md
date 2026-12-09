# internal/bridge/manifests

## Purpose

`internal/bridge/manifests` embeds the manifest file of each bridge driver. It reads the table of drivers from those files: the driver names, the binary of each driver and the interactive driver of each family. The package imports nothing of the repository, so `bridge` and `llmroute` read one source.

## Design

- **One embedded source.** `FS` holds the `*.json` files. `bridge` keeps its own embed of the same files for its loader. `llmroute` calls `Binaries` and `InteractiveDrivers`. `bridge` imports `llmroute`, so `llmroute` cannot import `bridge`.
- **A target with a `base` has the binary of its base.** `agy-claude-tmux` and `claude-cloud` name no binary. `Binaries` takes the `binary` of the manifest in `base`. A base never names a base, so one step is enough.
- **A family has the driver `<family>-tmux`.** `InteractiveDrivers` maps each family to the manifest whose name ends in `TmuxSuffix`.

## Invariants

- **Each manifest has a binary.** `TestBinaries_NameEveryManifestWithItsOwnOrItsBaseBinary` pins the nine drivers and their binaries.
- **Each family has its tmux driver.** `TestInteractiveDrivers_MapEachFamilyToItsTmuxDriver` pins the five families.
- **The table agrees with the loaded manifests.** `TestC2878_002_RouteDriversAndBinariesAgreeWithTheLoadedManifests` compares `llmroute.Binary` with `bridge.LoadManifest` for each driver.

## Findings

- A manifest that the operator installs in the manifest directory is not in this table. `llmroute` knows the embedded drivers only, as it did before X9b.
