---
score_cap:
  - criterion: "A holder whose composed gate finishes a package every few minutes for 40 minutes is not stalled"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestRunsHeartbeat_ComposedGateFinishingAPackageEveryFewMinutesIsNeverStalled' ./internal/orchestrator"
  - criterion: "A holder whose gate writes log lines but finishes no package for 30 minutes is stalled"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestRunsHeartbeat_ComposedGateLogWritesWithoutAFinishedPackageStall' ./internal/orchestrator"
  - criterion: "Only the line of a finished package counts as progress"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestRunsHeartbeat_ComposedGateCountsOnlyTheLineOfAFinishedPackage' ./internal/orchestrator"
---

# Eval: A composed gate counts finished packages as progress

> Pins the lane heartbeat of `RunsHeartbeat`. A holder in a composed gate over 30 minutes got a
> `LOOP_ORCH_LANE_STALLED` line although its packages passed (wave 197, cycle 2765). The heartbeat
> now counts the line of a finished package in `composed-gate-*.log`, never a log write.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| progressing-gate | A package finished every 4 minutes for 40 minutes gives no stall | 6/10 | `go test -run TestRunsHeartbeat_ComposedGateFinishingAPackageEveryFewMinutesIsNeverStalled` |
| noisy-gate | Log lines with no finished package stall at 30 minutes | 7/10 | `go test -run TestRunsHeartbeat_ComposedGateLogWritesWithoutAFinishedPackageStall` |
| line-kinds | `ok`, `FAIL` and `?` package lines count; `--- FAIL`, a bare `FAIL` and echoes do not | 6/10 | `go test -run TestRunsHeartbeat_ComposedGateCountsOnlyTheLineOfAFinishedPackage` |
