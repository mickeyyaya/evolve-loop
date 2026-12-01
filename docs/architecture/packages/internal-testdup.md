# internal/testdup

## Purpose

`internal/testdup` counts the extra copies of equal helper bodies in the runtime test files. It is the duplicate ratchet of [test-system.md](../test-system.md) section 6.4.

## Design

- `Scan` parses each `_test.go` file and takes each function that is not a `Test`, `Benchmark`, `Fuzz` or `Example` entry and has two statements or more.
- The body is normalized from its token stream. Spacing, blank lines and comments do not change it. The name and the file do not enter it.
- `Copies` is the sum of (sites - 1) of each group of equal bodies.
- `Scan` skips `vendor`, `testdata`, hidden and underscore directories.
- An `acs/<dir>` directory is read only when it is newer than the baseline date. The age comes from the commit of its files. A fresh checkout makes each mtime new. An untracked directory uses the newest mtime.
- A directory with a change against `HEAD` (`git diff --name-only HEAD`) is new. The ship gate runs before the landing commit, while the change is only staged. This rule makes the gate count the same directories as main counts after the landing ([incident 2026-11-09](../../incidents/2026-11-09-duplicate-ratchet-misses-staged-predicates.md)).
- `NormalizedBodies` returns the normalized body of each function with two statements or more in one parsed file, by function name. The TDD handoff floor uses it to find the kit function that has the same body as a copy.
- `GroupsUnder` keeps each group with a site under one directory. The TDD handoff floor of `internal/core` uses it for `acs/cycle<N>`.
- `Report.Keys` gives one key for each site of each group. A key is the first 16 hex characters of the SHA-256 of the normalized body, a space and the site.
- A site is the file path, a colon and the function name. For a method, the name has the receiver type in front, for example `file:Recv.Name`. Two equal methods of one name in one file then have two different keys. The generic type parameters and the pointer mark are not part of the receiver type.
- `go/.test-dup-baseline` holds one `date=` line and one `key=` line for each baseline site, in sorted order.
- `Check` is a set difference. A key in the report and not in the baseline fails with `ErrNewDuplicate` and names the new site.
- A body with two baseline sites fails when a third site appears, because the third key is not in the baseline.
- A key in the baseline and not in the report does not fail. It is slack for the boundary prune.
- `ParseBaseline` returns `ErrBaselineFormat` for an old `count=` line, for a malformed key line and for a missing date.

## Invariants

- Two production-path callers use the package:
  - the structure test `TestTestDuplicates_TheCountOfCopiesEqualsTheBaseline` in `internal/repocontract`, which calls the run function of the registry entry;
  - the TDD handoff floor `tddPredicateFloor` in `internal/core`.
- A lane that removes a copy never edits `go/.test-dup-baseline`. The key of the removed site stays as slack until the boundary prune.
- Each key is one line. Only the boundary prune and a console protected change write the baseline file. Two writers that change different keys touch different lines.
- A key hashes the body. A lane that edits the body of a baseline helper makes a new key and gets a red "new site". Until the prune verb exists, that edit needs a protected change by the console.

## Gate contract

- The registry entry `testdup-ratchet` in [internal-gateregistry.md](internal-gateregistry.md) runs this package. [gate-contract.md](../gate-contract.md) section 6.4 has the design.
- The structure test `TestTestDuplicates_TheCountOfCopiesEqualsTheBaseline` calls that run function from an external test package of `internal/repocontract`.
- The package is on the protected surface. A lane cannot write it.
- `go/.test-dup-baseline` is outside the package. It is an `authority` input on the protected surface since G6, so a lane diff of it fails.
- A stale key does not fail the gate. The lane cannot write the baseline, so a red for a stale key fails each lane that removes a copy.
- The boundary prune that removes stale keys is not built yet. Until then the console removes them in a protected change.
