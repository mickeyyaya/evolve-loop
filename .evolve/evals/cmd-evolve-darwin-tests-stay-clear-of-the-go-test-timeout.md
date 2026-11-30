---
score_cap:
  - criterion: "A darwin package whose margin to the go test timeout is under the threshold in go/.test-latency.json fails the ratchet gate"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2723_00[12]' ./acs/cycle2723"
  - criterion: "The macOS CI ratchet step fails the job when cmd/evolve leaves under 10m of margin, read from the committed data"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2723_003 ./acs/cycle2723"
  - criterion: "No go test timeout or package p90 or cpu baseline is raised"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run TestC2723_004 ./acs/cycle2723"
  - criterion: "A malformed min_timeout_margin value is refused with exit 2 naming the key"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2723_005 ./acs/cycle2723"
---

# Eval: darwin package margin to the go test timeout

> Pins the margin gate of `cmd/testlatency`. On 2026-11-24 the macOS job of PRs 1789 and 1790 hit the 30m go test timeout in `cmd/evolve` on a slow runner, and the speed-adjusted CPU ratchet could not see it. The threshold lives in `go/.test-latency.json` under `min_timeout_margin`, keyed by OS. Source cycle: 2723.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| gate-fails-below-threshold | margin under the data threshold exits 1 and names the package | 4/10 | `go test -tags acs -run 'TestC2723_00[12]' ./acs/cycle2723` |
| ci-step-wired | the macOS ratchet step of go.yml enforces 10m for cmd/evolve | 5/10 | `go test -tags acs -run TestC2723_003 ./acs/cycle2723` |
| nothing-raised | timeout and baselines not raised | 3/10 | `go test -tags acs -run TestC2723_004 ./acs/cycle2723` |
| malformed-refused | bad threshold exits 2 | 7/10 | `go test -tags acs -run TestC2723_005 ./acs/cycle2723` |
