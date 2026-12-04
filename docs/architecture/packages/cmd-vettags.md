# cmd/vettags

## Purpose

`cmd/vettags` derives every custom build tag set from Go source files and runs `go vet` over each set. The `lint` job in `.github/workflows/go.yml` runs this command on every change so tag-gated code cannot rot.

## Design

- The `main` package holds only the call to `ciparity.VetTagsMain` ([internal-ciparity.md](internal-ciparity.md)).
- `-dir` sets the module directory to scan, and defaults to `.`.
- `-list` prints each derived build tag set on its own line without vetting.
- `ciparity.BuildTagSets` inspects `//go:build` lines before the `package` clause in `.go` files. It omits `testdata`, `vendor`, hidden directories, underscore directories, nested modules, `ignore`, and platform or release atoms.
- `ciparity.VetBuildTags` runs `go vet -tags <set>` over every matching package outside `acs/cycle<digits>`.

## Invariants

- The command fails when the module has no custom build tag or when any derived set fails `go vet`.
- Point-in-time cycle predicate directories (`acs/cycle<digits>`) stay outside the vet scope, while `acs/regression`, `acs/redteam`, and normal packages remain checked.
- A change to tag derivation or vet scope belongs in `internal/ciparity`, never here.
