---
score_cap:
  - criterion: "the cache rows compare allocated bytes with the trim counter through the real gc review verb"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestX13Review_(TheCacheCounterRowFailsWhenAllocatedBytesOutrunWhatTheTrimCounts|ManyFilesUnderOneBlockPassTheCacheRowsAndStayOnDisk|TheCounterToleranceComesFromThePolicy)$' ./internal/cli/gccmd"
  - criterion: "free disk under gc.disk_warn_gb fails the disk rows and no FAIL row has action none"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestX13Review_FreeDisk(Under|Over)TheWarnLevel' ./internal/cli/gccmd"
  - criterion: "a FAIL row with retry runs apply once more and the record holds both readings"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestX13Review_AFailRowRunsItsApplyOnceMoreAndTheRecordHoldsBothReadings$' ./internal/cli/gccmd"
  - criterion: "the boundary chain runs the review once, after gc and before the launch, and a failed step never stops the chain"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestX13Review_(TheBoundaryChainRunsTheReviewOnceAfterGCAndBeforeTheLaunch|AFailingReviewStepNeverStopsTheChainBeforeTheLaunch)$' ./cmd/evolve"
  - criterion: "every registered check has a review row"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestX13Review_(EveryRegisteredCheckHasAReviewRow|ACheckWithNoReviewRowIsNamedByTheGuard)$' ./internal/gc"
---

# Eval: evolve gc review at wave end

> Pins the static wave-end review of plan section 13 (D27 to D30, component X13). In wave 186 the Go build cache was 44 GB by du while the trim counted 20.9 GB, and free disk fell to 5 GiB. The review prints one reading, threshold, verdict and action per check and records it in .evolve/gc-reviews/wave-N.json. Source incident: cycle 2772 task recycle-x13-wave-end-review.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| cache-counter | allocated bytes against the trim counter | 6/10 | `go test -run TestX13Review_TheCacheCounterRow... ./internal/cli/gccmd` |
| disk-row | free disk under the warn level fails | 6/10 | `go test -run TestX13Review_FreeDisk... ./internal/cli/gccmd` |
| retry-apply | second reading after apply | 7/10 | `go test -run TestX13Review_AFailRowRunsItsApplyOnceMore... ./internal/cli/gccmd` |
| boundary-order | one step between gc and launch, advisory | 7/10 | `go test -run TestX13Review_TheBoundaryChain... ./cmd/evolve` |
| registry-guard | no check without a review row | 7/10 | `go test -run TestX13Review_EveryRegisteredCheck... ./internal/gc` |
