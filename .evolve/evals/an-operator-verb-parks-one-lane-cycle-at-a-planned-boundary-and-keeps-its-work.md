---
score_cap:
  - criterion: "evolve cycle park ends a live build lane with the PARKED outcome, stops its owner, keeps its worktree, commits and item, and returns the item to the next wave"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_001' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_001'"
  - criterion: "The verb refuses a lane in the ship phase or in the land step, names the phase, and changes nothing"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_002' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_002'"
  - criterion: "A parked lane releases its run lease at once so no live run remains and the pool slot is free"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_003' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_003'"
  - criterion: "A parked cycle resumes from its saved phase with every commit and the uncommitted work of its worktree"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_004' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_004'"
  - criterion: "A missing or malformed argument exits 10, an unknown cycle exits 11, and neither changes the lane"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_005' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_005'"
  - criterion: "The park tests run in parallel because the signal sender is injected, so the parallel-default gate passes"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_006' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_006'"
  - criterion: "A park that fails after its record step leaves no park record, signals no owner and keeps the lease, so a later real failure of the lane is never reported as deferred"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -v -run '^TestC2867_007' ./acs/cycle2867 | grep -q -- '--- PASS: TestC2867_007'"
---

# Eval: evolve cycle park for one lane cycle

> Pins the operator verb that parks one live lane cycle at a planned boundary and keeps its work. Before it, an
> operator could only stop the whole loop with wave stop, or seal one cycle with cycle reset, which loses the
> lane. Source: inbox item an-operator-verb-parks-one-lane-cycle-at-a-planned-boundary-and-keeps-its-work. Cycle 2839 built the verb and failed only the
> parallel-default gate, because its signal sender was a process global; cycle 2867 pins the injected sender and, after its audit, the lifecycle of the park record (M1) and the build-order race of predicate 001 (M2).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| park-keeps-work | evolve cycle park ends a live build lane with the PARKED outcome | 4/10 | `go test -tags acs -run '^TestC2867_001' ./acs/cycle2867` |
| boundary-refusal | The verb refuses a lane in the ship phase or in the land step | 5/10 | `go test -tags acs -run '^TestC2867_002' ./acs/cycle2867` |
| slot-and-cell | A parked lane releases its run lease at once so no live run remains and the pool slot is free | 5/10 | `go test -tags acs -run '^TestC2867_003' ./acs/cycle2867` |
| resume-intact | A parked cycle resumes from its saved phase with every commit and the uncommitted work of its worktree | 5/10 | `go test -tags acs -run '^TestC2867_004' ./acs/cycle2867` |
| usage-codes | A missing or malformed argument exits 10 | 6/10 | `go test -tags acs -run '^TestC2867_005' ./acs/cycle2867` |
| parallel-default | The park tests run in parallel because the signal sender is injected | 6/10 | `go test -tags acs -run '^TestC2867_006' ./acs/cycle2867` |
| failed-park-no-record | A park that fails after its record step leaves no park record and keeps the lease | 6/10 | `go test -tags acs -run '^TestC2867_007' ./acs/cycle2867` |
