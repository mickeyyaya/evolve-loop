---
score_cap:
  - criterion: "A holder that heartbeats and marked the land step is not broken at MaxHold; it is lost only after MaxHold plus the land grace"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -race -run '^TestHeartbeatCap_ALandingHolderThatBeatsIsNotBrokenAtMaxHold$' ./internal/shipwindow"
  - criterion: "A holder that is not landing, or that does not heartbeat, is still broken at MaxHold"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -race -run '^(TestHeartbeatCap_AHolderThatIsNotLandingIsBrokenAtMaxHold|TestHeartbeatCap_AHolderThatDoesNotBeatIsBrokenByAWaiterAtMaxHoldEvenWhenLanding)$' ./internal/shipwindow"
  - criterion: "A landing that starts under a lost lease delivers no record at enforce and fails with the transient rebase code"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -tags integration -run '^TestLandLostLease_ALeaseLostBeforeTheLandStepDeliversNoRecord$' ./internal/phases/ship"
  - criterion: "The lost-lease error and the lease-broken signal carry the step the holder was in"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -race -run '^TestHeartbeatCap_TheLostErrorNamesTheStepOfTheHolder$' ./internal/shipwindow && go test -count=1 -run '^TestShipWindowLost_TheSignalCarriesTheStepOfTheHolder$' ./internal/phases/ship"
  - criterion: "The production ship landing marks the land step on the held lease"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -tags integration -run '^TestLandLostLease_ALiveLeaseDeliversAndTheLandStepSparesItAtTheCap$' ./internal/phases/ship"
---

# Eval: the ship-window hard cap spares a hold that is landing

> Pins the fix for wave 198 cycle 2780. That lane held the ship window for 3690.7 s. The 60 minute hard cap removed the lease and marked it lost. The lane then delivered a record to wave 2773 for a landing that did not push, and the push check failed. The lane rebuilt from scratch (attempt 3/11). The fix has two parts: the cap grants a land grace to a holder that heartbeats and marked the land step, and a landing that starts under a lost lease delivers nothing.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| cap-spares-landing | A beating holder in the land step survives MaxHold and is lost at MaxHold plus the grace | 4/10 | `TestHeartbeatCap_ALandingHolderThatBeatsIsNotBrokenAtMaxHold` |
| cap-keeps-silent-holder | A non-landing or silent holder is still broken at MaxHold | 5/10 | `TestHeartbeatCap_AHolderThatIsNotLandingIsBrokenAtMaxHold` |
| no-record-under-lost-lease | A lost lease at the land step leaves no delivered record | 4/10 | `TestLandLostLease_ALeaseLostBeforeTheLandStepDeliversNoRecord` |
| signal-names-step | The break signal carries the step | 6/10 | `TestHeartbeatCap_TheLostErrorNamesTheStepOfTheHolder` |
| caller-marks-landing | The ship landing calls the marker | 5/10 | `TestLandLostLease_ALiveLeaseDeliversAndTheLandStepSparesItAtTheCap` |
