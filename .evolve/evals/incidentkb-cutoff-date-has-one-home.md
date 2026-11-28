---
score_cap:
  - criterion: "The package note and the plan state no literal date equal to incidentkb.LegacyCutoff"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2697_00[12]_' ./acs/cycle2697"
  - criterion: "The two documents pass ste-lint --strict with 0 findings"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2697_005_' ./acs/cycle2697"
---

# Eval: The incident-record legacy cutoff date has one home

> Pins that the date of incidentkb.LegacyCutoff lives only in go/internal/incidentkb/types.go. The package note and the plan name the constant, not the date. Source: architecture review of PR 1791 (cycle 2697 inbox item incidentkb-cutoff-date-has-one-home).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| no-literal | No cutoff literal in the two documents | 6/10 | `go test -tags acs -run 'TestC2697_00[12]_' ./acs/cycle2697` |
| ste-lint | 0 findings on the two documents | 5/10 | `go test -tags acs -run TestC2697_005_ ./acs/cycle2697` |
