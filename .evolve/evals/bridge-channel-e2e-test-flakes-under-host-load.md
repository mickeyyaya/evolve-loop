---
score_cap:
  - criterion: "A request, its answer and its idle marker that land in one producer poll keep the answer in the response span"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2750_001' ./acs/cycle2750"
  - criterion: "The deterministic starved-producer reproducer of the claude-span e2e exists and passes under -race"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2750_004' ./acs/cycle2750"
  - criterion: "The claude-span e2e and its starved reproducer pass 20 of 20 runs beside a CPU load"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2750_005' ./acs/cycle2750"
  - criterion: "No fixed sleep, wall-clock deadline or raised backstop decides the span recovery in the harness"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2750_00[78]' ./acs/cycle2750"
  - criterion: "The whole e2e family and the host-lag reproducer pass under -race beside a CPU load"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2750_00[69]' ./acs/cycle2750"
---

# Eval: Channel e2e claude-span under host load

> Pins the fix for `TestChannelE2E_RealFixtures_ClaudeSpan` failing at the P0b commit gate on 2026-12-02 beside two builders.
> The cause is in `phasestream.Normalizer.Poll`: it classifies the stdout lines of a poll before the stderr breadcrumbs.
> When a starved producer sees `inject_applied`, the answer text and `idle_reached` in one poll, the span starts after the answer and is empty.
> `TestC2750_001` reproduces it with no clock and no load.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| same-poll-span | Answer stays in the span when request and answer share a poll | 4/10 | `go test -tags acs -run TestC2750_001 ./acs/cycle2750` |
| starved-reproducer | Deterministic e2e with a held producer passes | 5/10 | `go test -tags acs -run TestC2750_004 ./acs/cycle2750` |
| loaded-20-of-20 | 20 of 20 runs beside a CPU load | 5/10 | `go test -tags acs -run TestC2750_005 ./acs/cycle2750` |
| no-clock | No fixed sleep or wall-clock budget; no raised backstop | 6/10 | `go test -tags acs -run 'TestC2750_00[78]' ./acs/cycle2750` |
| family-under-race | Family passes under -race beside load | 5/10 | `go test -tags acs -run 'TestC2750_00[69]' ./acs/cycle2750` |
