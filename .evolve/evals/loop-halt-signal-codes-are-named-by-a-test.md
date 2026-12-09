---
score_cap:
  - criterion: "Every exported symbol of cmd/evolve, CodeLoopHalt and CodeLoopZeroShipHalt included, is named by a cmd/evolve test"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2880_001 ./acs/cycle2880"
  - criterion: "A test that names CodeLoopZeroShipHalt fails when the zero-ship breaker emits another code"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2880_002 ./acs/cycle2880"
  - criterion: "A test that names CodeLoopHalt fails when the boundary halts emit another code"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2880_003 ./acs/cycle2880"
  - criterion: "go/.apicover-enforce lists ./cmd/evolve exactly once"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2880_004 ./acs/cycle2880"
---

# Eval: Name the two loop halt codes in a test and enrol cmd/evolve in the API-coverage gate

> Pins the inbox item `loop-halt-signal-codes-are-named-by-a-test` (cycle 2880). Existing tests assert the halt codes by string literal, so the apicover gate sees `CodeLoopHalt` and `CodeLoopZeroShipHalt` as unnamed and `cmd/evolve` cannot join `go/.apicover-enforce`. The eval keeps the fix: tests name the constants and assert the emission, and the package stays enrolled.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| named-exports | no unnamed exported symbol in cmd/evolve | 6/10 | `go test -tags acs -run TestC2880_001 ./acs/cycle2880` |
| zero-ship-emission | the zero-ship code emission is asserted | 6/10 | `go test -tags acs -run TestC2880_002 ./acs/cycle2880` |
| loop-halt-emission | the boundary halt code emission is asserted | 6/10 | `go test -tags acs -run TestC2880_003 ./acs/cycle2880` |
| enrolment | cmd/evolve is in the enforce list | 5/10 | `go test -tags acs -run TestC2880_004 ./acs/cycle2880` |
