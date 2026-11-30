---
score_cap:
  - criterion: "The wave latency check reports a ship-wait-dominated wave ok through the real CLI"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2738_001 ./acs/cycle2738"
  - criterion: "The wave latency check still breaches a wave whose build host gates dominate"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2738_002 ./acs/cycle2738"
  - criterion: "The ship-wait regression tests of lanetime pass"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'ShipTime|BuildHostGatesStill|ALockWaitInsideShip' ./internal/lanetime"
---

# Eval: Wave latency breach from wave 166

> Pins the wave latency check through its production caller, `evolve wave latency --check`. Ship has no model call, so its whole span was counted as host gate time. The fix in `lanetime.Check` leaves ship out of the gate share. Source incident: wave latency breach from wave 166, cycles 2721 and 2738.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| ship-wait-ok | A ship-wait wave is ok at gate share 0 | 6/10 | `go test -tags acs -run TestC2738_001 ./acs/cycle2738` |
| build-still-breaches | Build host gates still breach | 7/10 | `go test -tags acs -run TestC2738_002 ./acs/cycle2738` |
| unit-regression | The three lanetime regression tests pass | 6/10 | `go test -run 'ShipTime|BuildHostGatesStill|ALockWaitInsideShip' ./internal/lanetime` |
