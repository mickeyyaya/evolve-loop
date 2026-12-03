---
score_cap:
  - criterion: "a lsof that never returns cannot stop the go build cache trim"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestGCGoCache_AFakeLsofThatNeverReturnsStillTrimsTheAgedEntryAndSparesTheFreshOne$' ./internal/cli/gccmd"
  - criterion: "over the cap the trim takes least recently used first and never an entry used inside the last hour"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestGCGoCache_OverTheCapTheLeastRecentlyUsedGoFirstAndNothingUsedInTheLastHourGoes$' ./internal/cli/gccmd"
  - criterion: "each go cache trim emits one signal per reason with the bytes removed"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run '^(TestGCGoCache_ATrimSignalsTheBytesItRemovedWithTheReasonTtl|TestGCGoCache_ATrimToTheCapSignalsTheBytesItRemovedWithTheReasonCap|TestGCGoCache_ATrimByBothRulesSignalsOnceForEachReason|TestGCGoCache_TheWaveEndGCSignalsItsTrim|TestMidWave_ItsCacheTrimSignalsTheBytesAndTheReason)$' ./internal/cli/gccmd"
---

# Eval: the go build cache trim signals each trim and never waits on lsof

> Pins the trim of the go build cache on a loaded host. Incident of 2026-12-01
> (cycle 2758 lane): free disk fell from 44 GiB to 20 GiB while the trim spared
> every entry for a lsof that timed out. The signal HOST_GOCACHE_TRIMMED shows the
> effect of each trim in the signal stream.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| no-lsof | a hung lsof does not block the trim | 7/10 | `go test -run TestGCGoCache_AFakeLsofThatNeverReturns...` |
| lru-cap | cap trims least recently used first, spares the last hour | 7/10 | `go test -run TestGCGoCache_OverTheCap...` |
| trim-signal | one signal per reason with bytes removed | 8/10 | `go test -run TestGCGoCache_ATrim...` |
