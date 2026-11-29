---
score_cap:
  - criterion: "A second console full suite during a live wave is refused with the holder pid named"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2707_001|TestC2707_005|TestC2707_006' ./acs/cycle2707"
  - criterion: "With no live wave, or a wave whose owner is dead, evolve wave suite runs the suite"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2707_002|TestC2707_004' ./acs/cycle2707"
  - criterion: "The refusal text names the rule and the wave pid"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2707_003' ./acs/cycle2707"
---

# Eval: console full-suite slot during a wave

> Pins the guard of inbox item console-full-suite-guard-during-a-wave. During wave 185 the console ran three review agents in parallel, each with a full race suite, and the host load reached 70 to 120. The rule of at most 1 console full suite was a memory note. Cycle 2707 makes it a verb: `evolve wave suite` takes one slot while a wave runs and refuses a second request with the holder and the wave pid.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| refusal | second request refused, holder named, suite not started; a dead or finished holder frees the slot | 4/10 | `go test -tags acs -run 'TestC2707_001\|005\|006' ./acs/cycle2707` |
| no-wave-runs | no live wave, or a dead wave owner, runs the suite | 5/10 | `go test -tags acs -run 'TestC2707_002\|004' ./acs/cycle2707` |
| refusal-text | text states the rule and the wave pid | 6/10 | `go test -tags acs -run TestC2707_003 ./acs/cycle2707` |
