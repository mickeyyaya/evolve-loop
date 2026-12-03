---
score_cap:
  - criterion: "A wave whose free slots came from an operator-chosen pool close is not a breach, through the real wave latency CLI"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2762_001|TestC2762_002' ./acs/cycle2762"
  - criterion: "A defect idle cause and a host gate breach still breach beside an operator stop"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2762_003|TestC2762_004' ./acs/cycle2762"
  - criterion: "The close-cause regression tests of lanetime pass"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestCheck_(IdleSlotsOfAnOperatorChosen|AnOperatorChosenClose|AWaveShapedLikeAFleet|AnOperatorStopDoes|ADefectCauseOfTheClosing)' ./internal/lanetime"
---

# Eval: Wave latency breach from wave 163

> Pins the live-share rule of `lanetime.Check` for the idle causes that the pool stamps when it closes on purpose: `operator_stop`, `system_halt` and `run_cap`. Waves 173 and 179 held 14.5 and 12.8 free slot-hours from `operator_stop`, and `Check` counted them as a shortfall. The tests keep each defect cause (`admission_refused`, `bench`, `host_pressure`, `disk_floor`) and the host gate share as breaches. Source incident: inbox item latency-wave-breach-from-wave-163, cycle 2762.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| close-cause-excused | An operator-chosen close leaves the wave out with a reason | 6/10 | `go test -tags acs -run 'TestC2762_001|TestC2762_002' ./acs/cycle2762` |
| no-masking | A defect cause and a gate breach still breach | 7/10 | `go test -tags acs -run 'TestC2762_003|TestC2762_004' ./acs/cycle2762` |
| unit-regression | The lanetime close-cause tests pass | 6/10 | `go test -run 'TestCheck_(IdleSlotsOfAnOperatorChosen|AnOperatorChosenClose|AWaveShapedLikeAFleet|AnOperatorStopDoes|ADefectCauseOfTheClosing)' ./internal/lanetime` |
