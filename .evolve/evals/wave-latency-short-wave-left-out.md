---
score_cap:
  - criterion: "A wave whose idle lane slots the pool itself stamped supply_empty or family_held is not reported as a breach"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestCheck_IdleSlotsTheWholeWaveLongFromAnExcusedCauseLeaveTheWaveOut|TestCheck_AnExcusedWaveCarriesAReasonSoTheOperatorSeesWhyItWasLeftOut' ./internal/lanetime"
  - criterion: "A wave idle from admission_refused, host_pressure, bench or an unknown cause still breaches the live-share floor"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run 'TestCheck_IdleSlotsOfADefectCauseStillBreach|TestCheck_ADefectCauseThatHoldsMostIdleHoursBreachesBesideExcusedIdle' ./internal/lanetime"
  - criterion: "Excused idle slots never hide a host gate share breach"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run TestCheck_ExcusedIdleSlotsDoNotHideAHostGateBreach ./internal/lanetime"
---

# Eval: wave latency check attributes idle lane slots to the pool's own cause

> Pins the live-share rule of `lanetime.Check` after cycle 2757. Waves 167 to 190
> breached because the check divided used slot-hours by all slot-hours, although
> the pool had stamped each idle stretch with its cause. Wave 190 ran one
> family:train chain (family_held, then supply_empty) on one lane of five while the
> census showed 29 admissible items, so the supply-short mark never fired. Idle
> hours from causes that are not a latency defect leave the capacity the floor is
> judged on; every other cause still breaches.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| excused-idle | supply_empty and family_held idle do not breach | 6/10 | `go test -run TestCheck_IdleSlotsTheWholeWaveLongFromAnExcusedCauseLeaveTheWaveOut` |
| defect-idle | admission_refused, host_pressure, bench and unknown still breach | 8/10 | `go test -run TestCheck_IdleSlotsOfADefectCauseStillBreach` |
| gate-independent | the gate share rule stays live beside excused idle | 8/10 | `go test -run TestCheck_ExcusedIdleSlotsDoNotHideAHostGateBreach` |
