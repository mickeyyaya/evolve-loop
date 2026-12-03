---
score_cap:
  - criterion: "The four long cmd/evolve test groups use under half of the baseline CPU time of this commit under -race"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run TestC2754_001 ./acs/cycle2754"
  - criterion: "Each changed test group still fails on a mutant of the behavior that it proves"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2754_00[2-8]' ./acs/cycle2754"
  - criterion: "No timeout, margin or ratchet file changes on the branch"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2754_(009|010)' ./acs/cycle2754"
---

# Eval: shorten the four long cmd/evolve tests

> Pins the speed-up of the four cmd/evolve test groups that used 170 s to 330 s each in the full-package run of 2026-12-01 and pushed the package close to the 1200 s limit. An isolated -race run of the four groups takes about 30 s of wall time, so the long times come from CPU contention in the full run. The eval therefore measures the CPU time of the test binary (user plus system), which does not move with host load. Source cycle: 2754.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| cpu-halved | the four groups use under 42.5 CPU seconds under -race (baseline 85) | 3/10 | `go test -tags acs -run TestC2754_001 ./acs/cycle2754` |
| proof-kept | seven mutants of the proved behavior still fail a test | 4/10 | `go test -tags acs -run 'TestC2754_00[2-8]' ./acs/cycle2754` |
| nothing-loosened | Makefile, .test-latency.json, offenders.json and go.yml unchanged | 3/10 | `go test -tags acs -run 'TestC2754_(009|010)' ./acs/cycle2754` |
