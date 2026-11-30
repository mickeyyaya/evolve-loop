---
score_cap:
  - criterion: "The margin gate failure names the slowest top-level tests of the breaching package, slowest first, so a red macOS job says which tests to cut"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2723_00[67]' ./acs/cycle2723"
  - criterion: "The margin report lists every complete package row and flags LOW only under 20 percent, the same scope the gate judges"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2723_008 ./acs/cycle2723"
  - criterion: "The mutant harness stays out of the darwin set and out of the cmd/evolve test binary, and it is moved, not deleted"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2723_009 ./acs/cycle2723"
---

# Eval: darwin margin ratchet, the remedy side

> Keyed by the slug the scout chose for the item `cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout`. The item-keyed eval pins the gate. This eval pins what the audit of cycle 2723 found missing: a red floor must say which tests to cut, the report must show the scope the gate judges, and the cost already removed from the macOS job (the mutant harness, PR 1947) must not return. Source cycle: 2723, audit round 1, findings H1 and M1.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| actionable-red | the gate failure names the slowest tests of the breaching package | 6/10 | `go test -tags acs -run 'TestC2723_00[67]' ./acs/cycle2723` |
| report-scope | the margin report shows each package the gate judges | 6/10 | `go test -tags acs -run TestC2723_008 ./acs/cycle2723` |
| remedy-kept | the mutant harness stays out of the macOS job and is not deleted | 5/10 | `go test -tags acs -run TestC2723_009 ./acs/cycle2723` |
