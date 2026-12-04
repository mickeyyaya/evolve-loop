---
score_cap:
  - criterion: "The dry-run gc socket test passes when a sibling test binary has registered a dir holding a dead per-run socket"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2776_001' ./acs/cycle2776"
  - criterion: "The dry-run gc socket test passes 200 of 200 runs under the sibling registry"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2776_002' ./acs/cycle2776"
  - criterion: "The dry-run gc socket test still passes with an empty registry"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2776_003' ./acs/cycle2776"
---

# Eval: gccmd dead-socket dry-run test flake

> Pins `TestGCSockets_ADryRunNamesADeadSocketAndLeavesItInPlace` against the shared
> test-socket registry at `$TMPDIR/evolve-test-socket-dirs`. Sibling test binaries
> in a batch register their socket dirs there, and the dry run lists every dead
> per-run socket in those dirs, so the output gains extra lines. Source incident:
> cycle 2776, inbox item gccmd-dead-socket-dry-run-test-flakes-in-batches.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| sibling-registry | The dry-run test passes beside a dead sibling socket | 6/10 | `go test -tags acs -run TestC2776_001 ./acs/cycle2776` |
| repeat-200 | 200 of 200 passes under the sibling registry | 7/10 | `go test -tags acs -run TestC2776_002 ./acs/cycle2776` |
| empty-registry | The test still passes with no sibling | 5/10 | `go test -tags acs -run TestC2776_003 ./acs/cycle2776` |
