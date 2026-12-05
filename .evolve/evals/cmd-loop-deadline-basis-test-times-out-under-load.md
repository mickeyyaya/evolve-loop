---
score_cap:
  - criterion: "the deadline-basis tests finish under 1 s at GOMAXPROCS=1 under a parallel CPU burner and never park on t.Parallel"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2793_001_' ./acs/cycle2793"
  - criterion: "twenty repeated runs of the deadline-basis tests pass under load with no pause event"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2793_002_' ./acs/cycle2793"
  - criterion: "the deadline-basis tests still pass in the package"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestNewLaneLeases_' ./cmd/evolve"
---

# Eval: cmd_loop_deadline_basis_test under load

> The three TestNewLaneLeases_ tests in cmd_loop_deadline_basis_test.go call t.Parallel(). Under host load the package timeout showed them parked at those calls, waiting for a parallel slot. They read run files only and use no wall clock, so no clock injection applies. Source incident: cycle 2793 inbox item cmd-loop-deadline-basis-test-times-out-under-load.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| serial-under-load | under 1 s at one proc, no pause event | 7/10 | `go test -tags acs -run TestC2793_001_ ./acs/cycle2793` |
| repeat-under-load | 20 runs pass, no pause event | 7/10 | `go test -tags acs -run TestC2793_002_ ./acs/cycle2793` |
| still-green | the tests pass | 6/10 | `go test -run ^TestNewLaneLeases_ ./cmd/evolve` |
