---
score_cap:
  - criterion: "evolve ci telemetry reports git and go spawn counts per package from spawns.ndjson"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2801_001|TestC2801_005' ./acs/cycle2801"
  - criterion: "a package with no spawn lines reports 0 and a run without spawns.ndjson reports the fields absent"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2801_002|TestC2801_003|TestC2801_004' ./acs/cycle2801"
  - criterion: "a malformed or package-less spawn line fails loudly with its line number and prints no report"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2801_006|TestC2801_007' ./acs/cycle2801"
---

# Eval: The CI telemetry report reads the per-package git and go spawn counts

> Pins the reader of spawns.ndjson in `evolve ci telemetry` (ci-wall-time plan C13). Each predicate drives the built CLI with a CI-run directory and reads the JSON or markdown report. Source incident: cycle 2678 failed because its malformed-line predicate treated the documented exit 2 as "did not run"; the loud failure here is exit 2, no report on stdout, and a stderr line naming the line number.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| counts-per-package | git and go counts join by package | 5/10 | `go test -tags acs -run 'TestC2801_001|TestC2801_005' ./acs/cycle2801` |
| zero-versus-absent | no lines is 0, no file is absent | 6/10 | `go test -tags acs -run 'TestC2801_002|TestC2801_003|TestC2801_004' ./acs/cycle2801` |
| loud-failure | bad line exits 2 with no report | 7/10 | `go test -tags acs -run 'TestC2801_006|TestC2801_007' ./acs/cycle2801` |
