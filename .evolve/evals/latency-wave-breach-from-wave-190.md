---
score_cap:
  - criterion: "A wait on the integration-tier lock by the build floor retake is signalled as HOST_VERIFY_LOCK_WAIT, so the wave latency check takes it out of gate time"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsHostLockWaitTime$' ./internal/core"
  - criterion: "A free lock still signals no wait in the build floor retake"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestRetakeFloorRun_ARetakeThatFindsTheLockFreeSignalsNoLockWaitTime$' ./internal/core"
---

# Eval: wave latency breach from wave 190

> Pins the part of the wave 190-194 gate-share breach that the lane time check can attribute and that a lane can fix. The build floor retake waits up to five minutes on the integration-tier lock and emits no HOST_VERIFY_LOCK_WAIT, so `lanetime.Check` counts the wait as host gate time. Source incident: cycle 2752, wave 194 gate share 32.6% against a ceiling of 25.0%. The same gap in the audit CI-parity gate (`tierlock.go`, a protected path) is a console follow-up. The larger share of the gate time is real host work, and the bounds in policy.json must not move to hide it.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| tier-lock-wait-floor | retake tier lock wait is signalled | 6/10 | `go test -run '^TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsHostLockWaitTime$' ./internal/core` |
| free-lock-quiet | a free lock signals no wait | 5/10 | `go test -run 'FindsTheLockFree' ./internal/core` |
