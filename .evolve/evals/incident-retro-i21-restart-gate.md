---
score_cap:
  - criterion: "The boundary runs issue restart-check before loop-stop --release, and a refused check keeps the brake"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestBoundaryLaunchSteps_TheRestartCheckRunsBeforeTheRelease|TestBoundaryLaunchSteps_ARefusedRestartCheckKeepsTheBrake|TestBoundaryLaunchSteps_TheIssueVerbHasAProductionHandler)$' ./cmd/evolve"
  - criterion: "restart-check refuses a restart whose cause has no stored proof, whose fix is unmerged, or that has no recurrence monitor"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestRestartCheck_RefusesWithNoStoredProof|TestRestartCheck_RefusesAnUnmergedFixEvenWithAStoredProof|TestRestartCheck_RefusesWithNoRecurrenceMonitor)$' ./cmd/evolve"
  - criterion: "restart-check refuses while the trigger step still reads BRAKE in a new check-in and fails closed when the check-in cannot be read"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestRestartCheck_RefusesWhenTheTriggerStillReadsBrake|TestRestartCheck_ARefusedCheckinReadIsNotContainment)$' ./cmd/evolve"
  - criterion: "Shadow mode logs the failing condition and continues; the mode comes from policy data, never from the environment"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestRestartCheck_ShadowModeLogsAndContinues|TestRestartCheck_TheModeComesFromPolicyNotTheEnvironment)$' ./cmd/evolve"
  - criterion: "An override needs a reason and writes one hash-chained timeline row"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestRestartCheck_AnOverrideNeedsAReasonAndWritesARow$' ./cmd/evolve"
  - criterion: "restart-check exits 0 when containment, countermeasure and monitor hold, and moves the record to restart-gated"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestRestartCheck_PassesWhenContainmentCountermeasureAndMonitorHold$' ./cmd/evolve"
---

# Eval: restart gate after a brake (I21, plan D31)

> Pins `evolve issue restart-check` and its boundary wiring. After a brake the boundary runs the check before
> `loop-stop --release`; the check passes only when containment, countermeasure and monitor hold
> (ADR-0175 decisions 16 to 19), at `shadow` first (decision 25), with an operator override that records
> its reason (decision 26). Source: plan `docs/plans/incident-retrospective-2026-11.md` D31 and I21.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| wiring | restart-check precedes the release; refusal keeps the brake | 4/10 | `go test -run TestBoundaryLaunchSteps_ ./cmd/evolve` |
| countermeasure and monitor | no proof, unmerged fix or no monitor refuses | 5/10 | `go test -run TestRestartCheck_Refuses ./cmd/evolve` |
| containment | trigger step reading BRAKE refuses; unreadable check-in fails closed | 5/10 | `go test -run TestRestartCheck_RefusesWhenTheTriggerStillReadsBrake ./cmd/evolve` |
| shadow and policy | shadow continues; mode from policy only | 6/10 | `go test -run TestRestartCheck_ShadowModeLogsAndContinues ./cmd/evolve` |
| override | reason required; one chained row | 6/10 | `go test -run TestRestartCheck_AnOverrideNeedsAReasonAndWritesARow ./cmd/evolve` |
| pass path | exit 0 and restart-gated | 5/10 | `go test -run TestRestartCheck_PassesWhen ./cmd/evolve` |
