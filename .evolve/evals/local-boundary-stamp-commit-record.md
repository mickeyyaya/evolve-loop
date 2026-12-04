---
score_cap:
  - criterion: "After a boundary at local that commits stamps, the head of main has a green strong record"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2769_001_' ./acs/cycle2769"
  - criterion: "A journey test runs the real sync-main at local in a temporary hub and asserts the record of the head"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestBoundaryStampHeadRecord$' ./cmd/evolve"
  - criterion: "A code change under the stamp commit never inherits a record"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2769_00[4-8]_' ./acs/cycle2769"
---

# Eval: Local boundary stamp commit carries the head record

> Pins the fix for the local boundary: `evolve sync-main` at local commits the loop's inbox stamps, and the new head of main must hold a green strong verdict record, or `evolve wave next` refuses to launch (S3-D22). The record carries forward only when the tree differs from a green strong parent only under `.evolve/inbox`. Source: inbox item `local-boundary-stamp-commit-leaves-the-head-without-a-record`, cycle 2769.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| head-record | The stamp head holds a green strong record | 4/10 | `go test -tags acs -run TestC2769_001_ ./acs/cycle2769` |
| real-journey | A journey test drives the real sync-main in a temporary hub | 5/10 | `go test -run ^TestBoundaryStampHeadRecord$ ./cmd/evolve` |
| no-inheritance | A code change, a red parent, a lane-only parent or a missing parent record is never carried | 4/10 | `go test -tags acs -run TestC2769_00[4-8]_ ./acs/cycle2769` |
