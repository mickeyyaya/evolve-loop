# internal/testselect

> Spec of record: [throughput-t3c.md](../throughput-t3c.md), slice 1. The slice is shadow only. It changes no verdict, no policy key and no input of a gate of today.

## Purpose

`internal/testselect` selects the packages whose tests a change can turn red. It gives a reason for each package. It is a leaf: it imports the standard library and its sub-package `testselect/modulefile` only. That sub-package also imports only the standard library. `Select` is a pure function of its `Input`.

## Design

- `Input` holds the changed paths, the graph, the rows and the pack. A `Change` holds a `Path` and an `OldPath`. A move gives both, and `Select` reads each of them.
- `ParseGraph` reads the JSON stream of `go list -e -test -json` for one module. It keeps each test binary with its module deps. It keeps each package line with its module deps and its embed patterns. It strips the ` [x.test]` suffix of a dep. A listing that it cannot parse is an error. The caller then records `Whole` with the cause `graph`.
- The reasons are `changed`, `importer`, `reader` and `pack`:
  - `changed`: the package of a changed `.go` file, and a package whose embed pattern covers a changed path. It is also the nearest listed package above any other changed path. A file below a `testdata` directory is never Go source.
  - `importer`: each package whose test binary or package line links a target. A target is the package of a changed non-test `.go` file, or a package whose non-test embed pattern covers a changed path. A package with no test file is an importer, because `go test ./...` builds it. A deleted package is a target, and its broken importers stay in the graph.
  - `reader`: each row whose path holds a changed path. The row `/` fires for each change. A row with test names selects those tests by name. A row with no names selects the package.
  - `pack`: each package that a pattern of the pack matches. It fires for each change.
- An embed pattern covers a path when `path.Match` matches the path or a directory above it, after the `all:` prefix is removed. A pattern that `path.Match` rejects covers the path, so an error makes the selection larger.
- A package that any reason other than a by-name row selects runs whole. Its `Tests` field is empty.
- `Select` is `Whole` with the cause `module` for `go/go.mod`, `go/go.sum` and a path below `go/vendor/`. A data file at the root of `go/` takes only its rows.
  - The list of these module files has one home: [internal-testselect-modulefile.md](internal-testselect-modulefile.md). `changedpkgs.PatternOf` reads the same list.
- `Escapes` lists each package outside the selection that is red. It also lists each red test of a by-name member whose test is not among its names. The caller calls `Escapes` only for a failed gate. Reds with no package and no key are therefore `unnamed`.
- `ClosureGap` lists the `importer` members that the composed scope does not keep. `Counts` counts each reason.
- `Record` and `Append` write one line to `.evolve/test-selection-shadow.ndjson`, in the form of the scoped re-check shadow.

## Invariants

- No package enters the selection with no reason.
- The closure follows the deps of the test binary, never the build deps alone.
- A change of only `_test.go` files adds no importer.
- Each fault resolves toward a larger run: the callers record `Whole` and the cause, and the gate of today runs.

## Callers

- `cmd/evolve/cmd_composition_selection.go` records the selection of each composed re-check after the gate results are fixed.
- [internal-testselect-inputs.md](internal-testselect-inputs.md) builds the `Input`.
- [internal-testselect-modulefile.md](internal-testselect-modulefile.md) holds the list of module files.

## Protection

The path `/go/internal/testselect/` is on the protected surface as a gate guarantee. The fragment covers `testselect/inputs` and `testselect/modulefile`. A lane cannot edit the selector, its inputs or the list of module files.

## Open items

- The shadow tests no `.go` file below `testdata`, and no cgo, assembler or `.syso` input. The module has no cgo, assembler or `.syso` input today. The spec defers both (section 14.2, S8).
