---
score_cap:
  - criterion: "SlotUse ends an open window at now, not at the last sample"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestSlotUse_AnOpenWindow' ./internal/lanetime"
  - criterion: "an ended wave keeps its window end whatever now is"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestSlotUse_AnEndedWaveKeepsItsWindowEnd' ./internal/lanetime"
  - criterion: "wave latency passes now into SlotUse from the production caller"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestWaveLatency_(AnOpenWave|AnEndedWave)' ./cmd/evolve"
---

# Eval: wave latency slot window reaches now

> Pins the window end of `lanetime.SlotUse`. An open wave in a quiet pool stopped its window at the last pool sample, so used slot-hours and the average live lanes drifted. The seam is a `now` argument; an ended wave keeps its end. Source incident: the lane inbox item `lane-time-window-ends-at-the-last-sample-so-wave-latency-slots-stall` (cycle 2798).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| open-window | window reaches now | 6/10 | `go test -run TestSlotUse_AnOpenWindow ./internal/lanetime` |
| ended-wave | ended wave end unchanged | 7/10 | `go test -run TestSlotUse_AnEndedWaveKeepsItsWindowEnd ./internal/lanetime` |
| caller | wave latency passes now | 6/10 | `go test -run TestWaveLatency_AnOpenWave ./cmd/evolve` |
