---
score_cap:
  - criterion: "A width over the measured capacity is refused with the measure named, through the policy entry point"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestAdmitWidth_' ./internal/policy"
  - criterion: "Wave 185 data fails at width 8 and wave 184 data passes at width 5 through the wave capacity verb"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestWaveCapacity_Wave18' ./cmd/evolve"
  - criterion: "The enforce flip of the host window at 12 lanes names the capacity check"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestEnforceFlipChecks_' ./internal/policy"
---

# Eval: A fleet width increase passes a verification capacity check

> Pins the capacity check of a fleet width increase. Wave 185 ran 8 lanes and shipped 0 of 9 cycles, because the host verification lock timed out 88 times. Wave 184 timed out once for each cycle. The check refuses a width when the lock timeouts for each cycle, scaled to that width, pass the bound in the policy. Source incident: wave 185.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| refuse-over-capacity | The policy entry point refuses a width over the capacity and names `lock_timeouts_per_cycle` | 5/10 | `go test -run TestAdmitWidth_ ./internal/policy` |
| wave-fixtures | Wave 185 fails at width 8 and wave 184 passes at width 5 through `evolve wave capacity` | 5/10 | `go test -run TestWaveCapacity_Wave18 ./cmd/evolve` |
| enforce-flip-precondition | The flip at 12 lanes lists the `capacity` check | 6/10 | `go test -run TestEnforceFlipChecks_ ./internal/policy` |
