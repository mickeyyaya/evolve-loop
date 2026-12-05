# Build Explanation — Cycle 2801

## Build Binding
- Cycle: 2801
- Base SHA: 8ec0b8b47abfe3150d778ec07e4a0b88470f0807

## Summary
The CI telemetry report now gives the git and go spawn counts of each package. It reads them from the optional file spawns.ndjson of a CI run.

## Rationale
The ci-wall-time plan needs the spawn count of each package in the same report as the wall time. The report already joins the rusage records by package, so the spawn records use the same join and the same line decoder.

## Changed Areas
- `go/internal/citelemetry/spawns.go` — decodes the spawn lines and counts git and go spawns for each package.
- `go/internal/citelemetry/spawns_test.go` — tests the counting, the line-numbered error and the table cells.
- `go/internal/citelemetry/packages.go` — adds the `spawns` field to a package and joins the counts by module prefix.
- `go/internal/citelemetry/citelemetry.go` — adds the spawn data to the artifacts of a job.
- `go/internal/citelemetry/parse.go` — reads spawns.ndjson and records if the file exists.
- `go/internal/citelemetry/markdown.go` — adds the git and go spawn columns to the package table.
- `docs/architecture/packages/internal-citelemetry.md` — describes the spawn rules.

## Design Decisions
A separate flag records if the file exists, because an empty file must give 0 and a missing file must give an absent field. A shard label gets no spawn counts, as for rusage, because a spawn line names a package only.

## Verification
The seven predicates of cycle 2801 pass, and the unit tests of the package pass. The ACS suite for cycle 2801 reports red=0.

## Compatibility
The JSON field `spawns` is new and optional. The markdown package table has two new columns.

## Limitations
The command does not count tools other than git and go.
