---
score_cap:
  - criterion: "A lane in phase ship stops blocking a pending todo on the same bare cell"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestCellRelease_AShipPhaseLaneNoLongerBlocksAPendingTodoOnItsBareCell$' ./internal/orchestrator"
  - criterion: "A lane in phase build still blocks the pending todo"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestCellRelease_ABuildPhaseLaneStillBlocksThePendingTodo$' ./internal/orchestrator"
  - criterion: "The release fires once per pair and a file of the final diff stays held until the first lane lands"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCellRelease_(AReleasedLaneIsAdmittedBesideOnceAndSignalsOnce|ASecondLaneOnAFileOfTheFinalDiffIsHeldUntilTheFirstLands)$' ./internal/orchestrator"
  - criterion: "The release signal names the holder, the freed cell and the admitted todo"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCellRelease_(TheSignalNamesTheHolderTheFreedCellAndTheAdmittedTodo|TheCodeIsRegisteredToTheLoopModule)$' ./internal/orchestrator"
  - criterion: "The production pool and the oversight reach the release"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestCellRelease_AShipWindowWaitingSignalOfALaneReleasesItsCellThroughTheOversight$' ./internal/orchestrator"
---

# Eval: A lane that waits for the ship window releases its admission cell

> Pins the release of the bare package cell of a lane in phase ship, with the
> files of its final diff kept as cells. Source incident: one cmd/evolve holder
> at ship idled every other cmd/evolve todo with the idle cause
> admission_refused (inbox item of cycle 2807).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| release | ship-phase lane frees the bare cell | 4/10 | `TestCellRelease_AShipPhaseLaneNoLongerBlocksAPendingTodoOnItsBareCell` |
| negative | build-phase lane still blocks | 5/10 | `TestCellRelease_ABuildPhaseLaneStillBlocksThePendingTodo` |
| once and held | one release per pair, final-diff file held | 6/10 | `TestCellRelease_AReleasedLaneIsAdmittedBesideOnceAndSignalsOnce` |
| signal | holder, cell and todo named | 6/10 | `TestCellRelease_TheSignalNamesTheHolderTheFreedCellAndTheAdmittedTodo` |
| caller proof | oversight feeds the phases | 5/10 | `TestCellRelease_AShipWindowWaitingSignalOfALaneReleasesItsCellThroughTheOversight` |
