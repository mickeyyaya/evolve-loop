# Build Explanation — Cycle 2768

## Build Binding
- Cycle: 2768
- Base SHA: a3848d1710f8b73a277ec76bacec64019bf95bd1

## Summary
Fixes the rotted `spike` build-tag test in `go/cmd/evolve/spike_advisor_live_test.go`. Adds source-derived build-tag vetting through `internal/ciparity`, `cmd/vettags`, and the CI `lint` job.

## Rationale
The `spike` test rotted because `config.Load` changed to take one argument (`registryPath`) while CI ran only `go vet ./...` and `GOOS=darwin go vet ./...`. Deriving every custom tag set directly from `//go:build` lines in source files keeps CI synced with new tags without maintaining a hand-written list.

## Changed Areas
- `.github/workflows/go.yml` — adds a hard-fail `go run ./cmd/vettags` step to the `lint` job so CI vets every derived custom build tag set.
- `docs/architecture/packages/cmd-vettags.md` — adds the package note for the new `go/cmd/vettags` entrypoint.
- `docs/architecture/packages/internal-ciparity.md` — documents `BuildTagSets`, `VetBuildTags`, `TagVetError`, and `VetTagsMain`.
- `go/cmd/evolve/spike_advisor_live_test.go` — updates `config.Load(registry, filterEvolveEnv(os.Environ()))` to `config.Load(registry)` so `go vet -tags spike ./cmd/evolve/` passes.
- `go/cmd/vettags/main.go` — adds the CLI entrypoint delegating to `ciparity.VetTagsMain`.
- `go/cmd/vettags/main_test.go` — tests `main` exit behavior and `-list` output against a fixture module.
- `go/internal/ciparity/buildtags.go` — implements `BuildTagSets`, `VetBuildTags`, `TagVetError`, and `VetTagsMain` using `go/build/constraint` DNF evaluation and package-scope filtering outside `acs/cycle<digits>`.
- `go/internal/ciparity/buildtags_test.go` — exercises all four exported symbols across expression variants, directory exclusions, cycle-dir exclusion, and failing tag sets.

## Design Decisions
Used `go/build/constraint.Parse` with a negation-normal-form / DNF solver over custom and platform atoms instead of regex extraction. Conjunctions (`alpha && beta`) need comma-joined `-tags alpha,beta`, disjunctions need separate runs, and negated or platform atoms need no extra tag. Excluded `acs/cycle<digits>` from `VetBuildTags` instead of editing ten archived cycle packages. That matches `evolve acs suite` scope and keeps `acs/regression`, `acs/redteam`, and normal packages checked.

## Verification
`go test -count=1 ./internal/ciparity ./cmd/vettags`, `go vet ./...`, `go vet -tags spike ./cmd/evolve/`, and `go test -tags acs -count=1 ./acs/cycle2768` all pass. `go run ./cmd/vettags` (all 7 real-tree sets green), `make -C go apicover APICOVER_PKGS=./internal/ciparity` (38/38 exported covered), and `evolve docs ste-lint --strict` (0 findings) also pass.

## Compatibility
Existing CI jobs (`build-test`, `build-test-darwin`, `build-test-current`, `vet-current`, `vulncheck`) are unchanged. `cmd/vettags` fails with exit 1 on an empty or untagged tree so a mis-pointed `-dir` cannot pass silently.

## Limitations
`VetBuildTags` vets each derived custom tag set under the host `GOOS` and `GOARCH`. It does not cross-multiply every custom tag set by every OS; `GOOS=darwin go vet ./...` remains a separate step in `lint`.
