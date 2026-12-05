---
score_cap:
  - criterion: "On the cycles 2044 to 2046 fixture, the cache-read total is 26.25 M and equals the row sum"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_001' ./acs/cycle2799"
  - criterion: "The phase-timing view stays available as --source timing and an unknown source is refused"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_002' ./acs/cycle2799"
  - criterion: "--by phase,profile,purpose splits the total with no remainder"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_003' ./acs/cycle2799"
  - criterion: "--by with one dimension splits with no remainder and an unknown dimension is refused by name"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_004' ./acs/cycle2799"
  - criterion: "A wave with no landed cycle prints M2 as not defined, not as 0"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_005' ./acs/cycle2799"
  - criterion: "A wave with landed cycles prints M2 as the CWU of the wave divided by its landed cycles"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_006' ./acs/cycle2799"
  - criterion: "The report prints the share of unmeasured rows, including 0.0%"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_007' ./acs/cycle2799"
  - criterion: "The default weights give 97.0 CWU on the waves 141 to 143 fixture"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_008' ./acs/cycle2799"
  - criterion: "A policy weight override changes the CWU and a family without a policy key degrades to the default weights"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_009|TestC2799_010' ./acs/cycle2799"
  - criterion: "The new tokenreport package is enrolled in the apicover gate and names every exported function"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2799_011' ./acs/cycle2799"
---

# Eval: evolve tokens report reads llm-calls.ndjson

> Pins the contract of `evolve tokens report --source llm-calls` (plan T7 of
> docs/plans/token-telemetry-2026-10.md). The report must read the rows, so
> its cache-read total equals the row sum (G3: the timing view gave 18.60 M
> against 26.25 M). Every predicate drives the built `evolve` binary, so a
> seam with no production caller stays red. Source: cycle 2799 lane
> tokens-report-from-llm-calls.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| row-sum | Total equals the row sum, decoy cycles excluded | 6/10 | `TestC2799_001` |
| split | `--by` leaves no remainder, unset values grouped | 7/10 | `TestC2799_003`, `TestC2799_004` |
| m2-undefined | No landed cycle gives null, not 0 | 7/10 | `TestC2799_005`, `TestC2799_006` |
| unmeasured | Unmeasured share printed | 6/10 | `TestC2799_007` |
| cwu | 97.0 CWU, policy override, family degrade | 7/10 | `TestC2799_008` to `TestC2799_010` |
