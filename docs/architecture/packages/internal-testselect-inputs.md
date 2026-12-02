# internal/testselect/inputs

> Spec of record: [throughput-t3c.md](../throughput-t3c.md), decision D40. The slice is shadow only.

## Purpose

`internal/testselect/inputs` builds the `Input` of `testselect.Select`. The selector stays standard library only. This package holds the loader and the adapters, so a call site passes only the root, the base and the tags.

## Design

- `Loader.Graph` runs `go list -e -test -race -json=<fields> ./...` in the module directory. The fields are the import path, `ForTest`, the deps and the three lists of embed patterns. The JSON form keeps a quoted pattern with a space as one pattern. A join with a space cannot do this.
- The listing uses `-race` and the tags of the gate that it shadows. The composed `test` gate runs `make test`, and that target runs `go test -race`. The race flag adds the `race` build tag. A file that holds `//go:build race` can change the graph. A listing with no tags and no `-race` can miss it.
- The listing has a limit of 30 seconds. A listing that passes it, exits with a code, or cannot be parsed is an error.
- `Loader.Input` reads the changed paths through `changedpkgs.ChangedFilesChecked`. It keeps the `OldPath` of a move. It returns a `Fault` with a cause. The cause is `base` for an empty base, `diff` for a diff that git cannot read, and `graph` for a listing error.
- `Rows` converts `repocontract.DataFileReads()` into rows, and `repocontract.TreeReadingTests()` into rows at the path `/`. `Pack` returns `repocontract.Packages()`.
- `NewLoader` reads the module path from the import path of its own package.

## Invariants

- A fault is a value of the caller to record. It never changes a gate verdict.
- The package reads no environment value and prints none.
- The guard test `TestSelection_OnlyTheTiersAndTheBuildFloorImportTheSelector` is the list of record of the packages that import the selector. A new importer is added to that list in the same change.

## Callers

- `selectionShadow.build` in `cmd/evolve/cmd_composition_selection.go` calls `Loader.Input` with the base `main` and no tags.

## Not yet built

- The rows of `go/.test-reads`, the guard row and the expansion of tracked links come in slice 2.
