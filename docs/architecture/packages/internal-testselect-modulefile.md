# internal/testselect/modulefile

> Spec of record: [throughput-t3c.md](../throughput-t3c.md), decisions D1 and D7. The slice is shadow only.

## Purpose

`internal/testselect/modulefile` is the one home of the list of the module files. A module file is a path that changes the build of each package of the Go module: `go.mod`, `go.sum` and each path below `vendor/`. The package imports only the standard library.

## Design

- `ChangesEveryPackage(rel)` takes a path relative to the module directory `go/`. It returns true for `go.mod`, `go.sum` and a path below `vendor/`.
- Two rules read the list. `testselect.Select` returns `Whole` with the cause `module` (D7). `changedpkgs.PatternOf` maps a module file to `./...`, the whole-module scope of the composed gate.
- The architecture review of round 3 found two copies of the list, one in `testselect/select.go` and one in `changedpkgs/pathpattern.go`. If a change updates one copy only, the shadow records a narrow selection with no escape. The evidence for the enforce bar then shows a recall that is too high.
- The list is in a sub-package, not in `testselect`. The guard `TestSelection_OnlyTheTiersAndTheBuildFloorImportTheSelector` (AT6, D21) refuses an import of `testselect` by `changedpkgs`. `changedpkgs` takes one fact of the Go module from this package. It takes no run list.

## Invariants

- The list has one home. `TestPatternOf_TakesTheModuleFilesFromTheirOneHome` and `TestSelect_TakesTheModuleFilesFromTheirOneHome` fail when a rule keeps a private copy that differs from the list.
- A file at the root of `go/` other than `go.mod` and `go.sum` is not a module file. The selection gives it only its rows (D6). `PatternOf` maps it to `./...`, because its directory is the module root.

## Callers

- `isModuleFile` in `go/internal/testselect/select.go`.
- `PatternOf` in `go/internal/changedpkgs/pathpattern.go`.

## Protection

The fragment `/go/internal/testselect/` of the protected surface covers this package (D26). A lane cannot edit the list.
