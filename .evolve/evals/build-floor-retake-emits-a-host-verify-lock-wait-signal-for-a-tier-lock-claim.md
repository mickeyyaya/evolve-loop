---
score_cap:
  - criterion: "a retake claim on the tier lock emits a distinct tier-lock code and no HOST_VERIFY_LOCK_WAIT"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestRetakeFloorRun_AWaitOnTheIntegrationTierLock|TestAcquireFloorRetakeLock_AWaitThatEnds' ./internal/core"
  - criterion: "the lane-time lock wait totals exclude retake rows"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestReadCycles_ExcludesBuildFloorRetakeRows' ./internal/lanetime"
  - criterion: "the wave lock wait totals exclude retake rows"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestWaveLockTally_Excludes' ./cmd/evolve"
---

# Eval: build-floor retake signals the tier lock, not the host verification lock

> The build-floor retake claims the integration-tier lock, not the host verification lock. It used to emit HOST_VERIFY_LOCK_WAIT, so the retake wait inflated lock_wait_ms in the wave latency totals (wave199 readings). The retake now emits HOST_TIER_LOCK_WAIT, and the readers skip retake rows. Source incident: cycle 2816, continued in cycle 2860.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| distinct-code | the retake emits the tier code and no host code | 7/10 | `go test -run TestRetakeFloorRun_AWaitOnTheIntegrationTierLock ./internal/core` |
| lane-time-totals | lane-time totals exclude retake rows | 7/10 | `go test -run TestReadCycles_ExcludesBuildFloorRetakeRows ./internal/lanetime` |
| wave-totals | wave totals exclude retake rows | 7/10 | `go test -run TestWaveLockTally_Excludes ./cmd/evolve` |
