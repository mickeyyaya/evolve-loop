# Build Explanation — Cycle 2833

## Build Binding
- Cycle: 2833
- Base SHA: d68b10bf05667f44ca613f6cf3dd05e0a6b928fc

## Summary
`logRunIDShape` now derives from `logRunIDLayout` in `internal/gcpolicy`. `paths.SameFile` replaces the duplicate `os.SameFile` checks in `internal/gc` and `cmd/evolve`. `internal-gcpolicy.md` now lists all three log categories under `LogsTTLDays`.

## Rationale
Generating `logRunIDShape` directly from `logRunIDLayout` keeps one source of truth for the timestamp format. Placing `SameFile` in `internal/paths` reuses an enforced leaf package already imported across the CLI and tests instead of creating a new package.

## Changed Areas
- `go/internal/gcpolicy/logs.go` — derives `logRunIDShape` from `logRunIDLayout` through `layoutShape`, removing `logDigit` and the repeated concatenation so glob, regex, formatter, and parser share one definition.
- `go/internal/paths/paths.go` — adds `SameFile(a, b string, followLinks bool) bool` so callers share one `os.SameFile` helper while choosing `os.Stat` or `os.Lstat`.
- `go/internal/gc/logcatalog.go` — replaces the inline `os.Stat` + `os.SameFile` check in `isCurrentLog` with `paths.SameFile(path, current, true)` to keep symlink resolution.
- `go/cmd/evolve/cmd_boundary_log.go` — replaces the local `sameFile` helper with `paths.SameFile(link, dst, false)` to keep link-entry comparison with `os.Lstat`.
- `docs/architecture/packages/internal-gcpolicy.md` — updates the `LogsTTLDays` note to name the `dispatch`, `loop`, and `console` log categories.

## Design Decisions
`SameFile` accepts `followLinks bool` instead of a stat function parameter because the two callers only differ between `os.Stat` and `os.Lstat`. `isCurrentLog` keeps its `path == current` check ahead of `paths.SameFile` so equal non-existent paths still return `true`. `LogRunDirGlob` changes from `const` to `var` because `layoutShape` computes `logRunIDShape` at initialization; no caller uses `LogRunDirGlob` in a constant expression.

## Verification
All five `go/acs/cycle2833` predicates, `go vet`, `gofmt`, `evolve docs ste-lint --strict`, `internal/gcpolicy`, `internal/paths` (including `TestSameFile_FollowLinksControlsSymlinkResolution`), `internal/gc`, and `cmd/evolve` boundary-log tests pass.

## Compatibility
Run-id formatting, parsing, globbing, regex matching, `gc` current-run symlink protection, and `evolve boundary-log` legacy-log move behavior remain unchanged.

## Limitations
`layoutShape` maps each ASCII digit in the layout to a single-digit class and keeps other characters literal. A future layout with regex metacharacters can need explicit escaping.
