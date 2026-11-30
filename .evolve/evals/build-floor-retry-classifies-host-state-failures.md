---
score_cap:
  - criterion: "A repeated failure (same failed test, same failure lines, one tree) gets no further retake and one signal names its class"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/core -run 'TestFloorRetake_RepeatedFailure'"
  - criterion: "The per-cycle retake budget comes from policy data and stops the floor runs, in the unit floor and the cover floor"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/core -run 'TestFloorRetake_Budget' && go test -count=1 ./internal/policy -run 'TestPolicy_FloorRetake'"
  - criterion: "A retake is skipped while host load per core is over the policy threshold, and the output names the reading and the threshold"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/core -run 'TestFloorRetake_HostLoad'"
  - criterion: "The replay of the 14 floor runs of cycle 2707 grants at most the budget of retakes"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 ./internal/core -run 'TestFloorRetake_BudgetReplayOfCycle2707'"
---

# Eval: The build floor classifies a repeated host-state failure before a retry

> Pins the retake controller of `retakeFloorOutcome` (`go/internal/core/build_floor_retake.go`). Source incident: cycle 2707 ran its build floor 14 times (incident retrospective 2026-11, F2.19) while `TestDiskFloorOneHome_*` failed on the host go build cache (F2.20). Cause C2 of that retrospective is the hypothesis that the floor retry treated a repeated host-state failure as transient and added load. The replay test moves C2 from hypothesis: on the tree before this change the replay made 14 retakes in 14 floor runs.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| repeated-failure | same lines on two runs at one tree end the retakes; the signal names the class | 6/10 | `go test -run TestFloorRetake_RepeatedFailure ./internal/core` |
| budget | the retake budget of a cycle reads from policy data and binds both floors | 6/10 | `go test -run 'TestFloorRetake_Budget' ./internal/core` |
| host-load | a retake is skipped over the load threshold; reading and threshold are named | 6/10 | `go test -run TestFloorRetake_HostLoad ./internal/core` |
| replay | the 14 floor runs of cycle 2707 stay within the budget | 7/10 | `go test -run TestFloorRetake_BudgetReplayOfCycle2707 ./internal/core` |
