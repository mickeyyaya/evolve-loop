# Build Explanation — Cycle 2747

## Build Binding
- Cycle: 2747
- Base SHA: 49123fc42c66d8c39d67b22272131283330445fd

## Summary
`applyLandPatch` now checks rebuilt diff fidelity after a clean `git apply --3way`, and `.gitattributes` documents both hub `merge=union` rules.

## Rationale
`git apply --3way` exits 0 with no conflict marker when a `merge=union` rule keeps stale or duplicate lines. Checking per-file numstat and hunk change lines against the patch refuses silent keep-both drift before the worktree lands.

## Changed Areas
- `go/cmd/evolve/cmd_land.go` — adds `checkLandRebuildFidelity`, `landDiffMismatches`, `parseNumstatZ`, and `parseDiffHunkBodies` after a clean `git apply --3way` exit.
- `go/cmd/evolve/cmd_land_test.go` — adds unit tests for equal-numstat hunk mismatches, shifted offsets with footers, and `-z` rename normalization.
- `.gitattributes` — adds `CHANGELOG.md merge=union` beside `go/.apicover-enforce merge=union`, each with a reason comment block.
- `docs/architecture/packages/cmd-evolve.md` — documents the rebuild fidelity check and its pinned tests.

## Design Decisions
The fidelity check compares `git apply --numstat -z` and parsed `+`/`-` hunk change lines from the patch against `git diff-index --numstat -z -M HEAD` and `git diff-index -p -M HEAD`. Hunk headers and context lines are excluded because a valid 3-way apply shifts line offsets and adjacent context. Extracting the comparison into a separate `go/internal` package was rejected because `cmd_land.go` is the only caller.

## Verification
Targeted `cmd/evolve` land tests, `test/structure` union guard tests, `go vet`, `evolve docs ste-lint --strict`, and `evolve acs suite --cycle 2747` verify the change.

## Compatibility
`applyLandPatch`, `runLand --patch`, and `runLand --salvage` keep their CLI flags, exit codes, and untracked-archive restore behavior.

## Limitations
Patches with `rename from`/`rename to` rely on `-M` rename detection in `git diff-index` to match `git apply --numstat -z` destination paths.
