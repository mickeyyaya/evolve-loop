---
score_cap:
  - criterion: "Ship time with no model call is not counted as host gate time"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run TestCheck_ShipTimeWithNoModelCallIsNotHostGateTime ./internal/lanetime"
  - criterion: "Build host gates still breach beside a ship span"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run TestCheck_BuildHostGatesStillBreachBesideAShipSpan ./internal/lanetime"
  - criterion: "A lock wait inside ship does not discount the build host gates"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run TestCheck_ALockWaitInsideShipDoesNotDiscountTheBuildHostGates ./internal/lanetime"
---

# Eval: Ship wait is not host gate time in the wave latency check

> Pins the gate share of `lanetime.Check`: the ship phase has no model call, so its whole span was counted as host gate time, and one long ship breached the 25% ceiling alone (wave 189: ship 45.8% of lane time). Source incident: wave latency breach from wave 166, cycle 2721.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| ship-not-gate | Ship span adds nothing to the gate share | 6/10 | `go test -run TestCheck_ShipTimeWithNoModelCallIsNotHostGateTime` |
| build-still-breaches | Build host time still breaches | 7/10 | `go test -run TestCheck_BuildHostGatesStillBreachBesideAShipSpan` |
| ship-lock-wait | Ship lock wait does not reduce the build gate share | 6/10 | `go test -run TestCheck_ALockWaitInsideShipDoesNotDiscountTheBuildHostGates` |
