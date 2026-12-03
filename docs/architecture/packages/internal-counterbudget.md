# internal/counterbudget

## Purpose

`internal/counterbudget` is the one home of a recorded counter file. A counter test calls it to compare a count with the record on `main`.

## Design

- The file format is `{"recorded": N}`.
- `Read` returns `N` from the file.
- `Check` calls `Read` and compares a count with `N`.
- A count equal to or below `N` passes. A count above `N` fails.
- Three sentinel errors name the failure classes, so a caller uses `errors.Is`:
  - `ErrRecordAbsent`: the file does not exist.
  - `ErrRecordInvalid`: the file cannot be read, holds bad JSON, has no `recorded` field, or holds a negative value.
  - `ErrAboveRecord`: the count is above the record.
- Each error names the file path. `ErrAboveRecord` also names the count and the record.
- `gitstarts.Verify` delegates its record read and its comparison to this package. The contract has one home for all counter blocks of the performance budgets plan (component MB2).
- A file that exists but cannot be read, for example a directory, counts as invalid. Only a missing file counts as absent.

## Invariants

- An absent record fails. Pinned by `TestRead_RejectsBrokenRecords`.
- A bad JSON, a missing field and a negative value each fail with `ErrRecordInvalid`. Pinned by `TestRead_RejectsBrokenRecords`.
- A count above the record fails. An equal or lower count passes. Pinned by `TestCheck_AboveFailsEqualAndBelowPass`.
- The error of `Check` names the path, the count and the record. Pinned by `TestCheck_ErrorNamesPathGotAndRecorded`.
- `Read` returns the recorded value. Pinned by `TestRead_ReturnsRecordedValue`.
- `./internal/counterbudget` is enrolled in `go/.apicover-enforce`. Pinned by `TestAPICover_NamesEveryExportedSymbol`.

## Findings

- **Open: a counter that never reaches its seam reads 0 and passes.** The BB15 and integration BB4 counters fail on a count of 0, and the mainsync, gitexec, core BB3 and mergegate counters do not. If an operation later starts its process outside the seam, its count is 0 and its budget cannot fail. The follow-up is one rule in this package, so the guard has one home: a record above 0 needs a count above 0.
