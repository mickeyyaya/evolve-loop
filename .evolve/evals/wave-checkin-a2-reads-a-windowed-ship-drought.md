---
score_cap:
  - criterion: "A2 judges a STALL at drought_minutes and a BRAKE at twice that, from the ship times of the wave"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2862_002|TestC2862_006' ./acs/cycle2862"
  - criterion: "wave.checkin.drought_minutes (90) and window_minutes (120) have typed defaults and overrides"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2862_001|TestC2862_003' ./acs/cycle2862"
  - criterion: "the cumulative ship rate stays as a second reading and the reading names the idle cause of the wave supply"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2862_005|TestC2862_007|TestC2862_008' ./acs/cycle2862"
  - criterion: "the check-in verb fills the ship times and the supply from the plane"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestWaveCheckin_A2Drought' ./cmd/evolve"
---

# Eval: Wave check-in A2 judges a windowed ship drought

> Pins the A2 drought rule of `evolve wave checkin`. Wave 200 shipped 30 in 32 h, then nothing from 16:41Z to 21:20Z on 2026-12-07; the cumulative rate (0.94 ships/h) kept A2 at OK. Source incident: cycle 2862, inbox item `wave-checkin-a2-reads-a-windowed-ship-drought`, RCA E1.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| drought-tiers | STALL at 90 min, BRAKE at 180 min, wave 200 replay | 4/10 | `TestC2862_002`, `TestC2862_006` |
| typed-keys | two policy keys with defaults | 6/10 | `TestC2862_001`, `TestC2862_003` |
| second-reading | rate kept, idle cause named | 7/10 | `TestC2862_005`, `TestC2862_007`, `TestC2862_008` |
| wiring | the verb reads ship times and supply | 5/10 | `TestWaveCheckin_A2Drought*` |
