---
score_cap:
  - criterion: "The fourth build stop_review round without a floor step is refused and escalates as capability"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestStopReviewCap_FourthRoundWithoutAFloorStepIsRefusedAndEscalatesAsCapability$' ./internal/bridge/"
  - criterion: "A floor step between rounds resets the count"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestStopReviewCap_FloorStepAfterEveryRoundResetsTheCount|TestStopReviewCap_AFloorStepMidwayShiftsTheWindowByTheRoundsBeforeIt)$' ./internal/bridge/"
  - criterion: "The escalation report carries the worktree and the item ids"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestStopReviewCap_TheEscalationCarriesTheWorktreeAndTheItem$' ./internal/bridge/"
  - criterion: "The escalation emits one BRIDGE_STOP_REVIEW_CAP_REACHED signal with the cycle, the rounds and their times"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestStopReviewCap_TheEscalationEmitsOneSignalNamingTheCycleTheRoundsAndTheirTimes$' ./internal/bridge/"
  - criterion: "The escalation reads the lane items through the host pin reader, so a forged scope file cannot name them"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestLaneItemIDs_TheHostRecordWinsOverAForgedScopeFile$' ./internal/bridge/ && go test -count=1 -run '^TestPinFileRefs_OnlyTheListedPlacesOutsideCommittedsetNameThePinFile$' ./internal/committedset/ && go test -count=1 -run '^TestLaneScopeProjection_SingleWireShapeDeclaration$' ./internal/cycleoutcome/"
  - criterion: "The capped build exit carries cause stop_review_cap and is not an infra teardown"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestStopReviewCap_TheCappedExitNamesTheCapCauseOnTheArtifactTimeoutMarker$' ./internal/bridge/ && go test -count=1 -run '^TestStopReviewCap_IsAKnownCauseThatIsNotAnInfraTeardown$' ./internal/bridge/launchoutcome/"
---

# Eval: the build stop_review loop has a convergence cap

> Pins ADR-0126 (converge or escalate, never round 4) on the build phase's
> stop_review checkpoints. Source incident: cycle 2789 ran 7 stop_review rounds
> in 2.7 h with one floor step, and held a lane slot for 3.7 h without a ship.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| cap | round 4 refused, class capability | 4/10 | `go test -run TestStopReviewCap_FourthRound...` |
| reset | floor step resets the count | 5/10 | `go test -run TestStopReviewCap_FloorStep...` |
| carry | worktree and item in the report | 6/10 | `go test -run TestStopReviewCap_TheEscalationCarries...` |
| signal | one signal with cycle, rounds, times | 6/10 | `go test -run TestStopReviewCap_TheEscalationEmitsOneSignal...` |
| pin-reader | lane items come from the host record (cycle 2800 audit H1) | 5/10 | `go test -run TestLaneItemIDs_TheHostRecordWinsOverAForgedScopeFile` |
| cap-cause | capped exit is capability, not infra teardown (cycle 2800 audit M1) | 5/10 | `go test -run TestStopReviewCap_IsAKnownCauseThatIsNotAnInfraTeardown` |
