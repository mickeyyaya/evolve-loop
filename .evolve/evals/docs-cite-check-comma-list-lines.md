---
score_cap:
  - criterion: "A citation with a comma list that has an out-of-range part is reported line-out-of-range"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2805_001' ./acs/cycle2805"
  - criterion: "Valid comma lists stay clean"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2805_002' ./acs/cycle2805"
  - criterion: "evolve docs cite-check exits non-zero exactly when it prints a FAIL line"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2805_003' ./acs/cycle2805"
  - criterion: "Existing clean documents stay clean"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2805_004' ./acs/cycle2805"
---

# Eval: docs cite-check validates every part of a comma-list citation

> The citation pattern in `go/internal/citecheck/citecheck.go` accepts only `N` or `N-M`, so a span such as `file.go:1-2,9999` never matches and is skipped. The command then exits 0 with zero findings. Source: cycle 2805 inbox item docs-cite-check-comma-list-lines-and-fail-exit-code.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| comma-list-range | Out-of-range part is reported | 4/10 | `go test -tags acs -run TestC2805_001 ./acs/cycle2805` |
| comma-list-clean | Valid lists stay clean | 6/10 | `go test -tags acs -run TestC2805_002 ./acs/cycle2805` |
| exit-code | Exit code follows FAIL lines | 5/10 | `go test -tags acs -run TestC2805_003 ./acs/cycle2805` |
| no-regression | Clean documents stay clean | 6/10 | `go test -tags acs -run TestC2805_004 ./acs/cycle2805` |
