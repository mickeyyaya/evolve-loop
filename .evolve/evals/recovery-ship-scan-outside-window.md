---
score_cap:
  - criterion: "A recovery ship on an identical tree reuses the earlier green scan and no scan tally appears between SHIP_WINDOW_ACQUIRED and SHIP_LAND_STARTED"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2850_001' ./acs/cycle2850"
  - criterion: "A changed tree and a red scan are never reused; each runs its own scan"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2850_002|TestC2850_003' ./acs/cycle2850"
  - criterion: "A ship that holds no window scans every time, and each run keeps its own record"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2850_004|TestC2850_005' ./acs/cycle2850"
  - criterion: "The cycle ship phase is built with ship.ReuseScanOnSameTree as its RepoContract"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2850_006' ./acs/cycle2850"
  - criterion: "The ship package keeps its tests green"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/phases/ship"
---

# Eval: A recovery ship pays its scan outside the ship window

> Pins the reuse of the earlier green scan by a recovery ship whose tree did not change, the
> rule that a changed tree or a red scan is never reused, and the production wiring of the
> reuse. Source: wave 199, where ship_try_s was 4008.5 s of 13973.8 s of window hold. The
> reorder that scans a changed tree before the window grant needs the protected
> go/internal/core/ship_recovery.go and is a console follow-up, not a lane predicate.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| identical-tree reuse | no scan tally inside the window | 4/10 | `TestC2850_001` |
| negative pair | changed tree and red scan scan again | 5/10 | `TestC2850_002`, `TestC2850_003` |
| scope | no window, no reuse; one record per run | 6/10 | `TestC2850_004`, `TestC2850_005` |
| wiring | cmd_cycle.go builds the ship phase with the reuse | 5/10 | `TestC2850_006` |
