---
score_cap:
  - criterion: "A newest wave that is ok closes the breach run, and an open newest wave is left out"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2818_001|TestC2818_002' ./acs/cycle2818"
  - criterion: "A newest wave still in breach keeps the run at the alarm length"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2818_003 ./acs/cycle2818"
  - criterion: "Gate share counts build host time and neither ship time nor ship lock wait"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2818_004|TestC2818_005' ./acs/cycle2818"
---

# Eval: latency gate-share attribution

> Pins the arithmetic behind the wave latency breach item latency-wave-breach-from-wave-161
> (cycle 2818). The console verified on 2026-12-04 that the newest wave no longer breaches,
> so these checks hold the behavior in place and fail if a later change counts ship time or
> hides a breach.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| run-closes | ok or left-out newest wave leaves no alarm | 6/10 | `go test -tags acs -run TestC2818_001` |
| run-persists | breach newest wave keeps the alarm | 6/10 | `go test -tags acs -run TestC2818_003` |
| gate-share | ship and lock wait excluded | 7/10 | `go test -tags acs -run TestC2818_004` |
