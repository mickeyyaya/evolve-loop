---
score_cap:
  - criterion: "The cost line of evolve wave status counts the same ships as the outcome line when a wave has a resumed cycle"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestWaveStatus_OneShipCount$' ./cmd/evolve"
  - criterion: "The JSON report gives one ship count to the outcome, the cost and the landed measure"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestWaveStatus_OneShipCountInTheJSONReport|TestBuildWaveStatus_TheMeasureOfAWaveCountsTheCyclesOfTheOutcomeLine)$' ./cmd/evolve"
  - criterion: "A wave with no resumed cycle keeps its count"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestWaveStatus_AWaveWithNoResumedCycleKeepsItsCount$' ./cmd/evolve"
---

# Eval: one ship count in the wave status report

> The outcome line of `evolve wave status` counts the resumed cycles that landed. The cost line and the optimistic measure read the cycles above the floor only, so wave 156 showed 7 of 13 on one line and 3 of 9 on the next. This eval pins one count on every line. Source: inbox item wave-status-cost-line-uses-a-second-count, cycle 2876.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| text-journey | cost line count equals outcome line count | 4/10 | `go test -run TestWaveStatus_OneShipCount ./cmd/evolve` |
| json-journey | outcome, cost and landed share one count | 5/10 | `go test -run TestWaveStatus_OneShipCountInTheJSONReport ./cmd/evolve` |
| preservation | a wave with no resumed cycle keeps its count | 6/10 | `go test -run TestWaveStatus_AWaveWithNoResumedCycleKeepsItsCount ./cmd/evolve` |
