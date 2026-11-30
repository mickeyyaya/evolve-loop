---
score_cap:
  - criterion: "The wave latency check names the phase with the largest gate time in a breach, through the real CLI"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2741_001|TestC2741_002' ./acs/cycle2741"
  - criterion: "The wave latency check still breaches a gate-dominated wave and reports an ok wave with no cause"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2741_003 ./acs/cycle2741"
  - criterion: "The cause regression tests of lanetime pass"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestCheck_(ABreachNames|TheNamedGate|AWaveWithin|TheGateRuleStill)' ./internal/lanetime"
---

# Eval: Wave latency breach from wave 164

> Pins the gate share of `lanetime.Check` through its production caller, `evolve wave latency --check`. The measure of waves 184 to 194 shows that the breach is real host gate time after the lock wait and the ship span are taken out. A breach that names only a ratio does not say where the time went. The regression tests require the breach reason to name the phase with the largest gate time, judged after the lock wait. They keep the breach itself. Source incident: wave latency breach from wave 164, cycle 2741.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| cause-named | A breach names the largest gate phase, net of lock wait | 6/10 | `go test -tags acs -run 'TestC2741_001|TestC2741_002' ./acs/cycle2741` |
| no-masking | A gate-dominated wave still breaches, an ok wave has no reason | 7/10 | `go test -tags acs -run TestC2741_003 ./acs/cycle2741` |
| unit-regression | The four lanetime cause tests pass | 6/10 | `go test -run 'TestCheck_(ABreachNames|TheNamedGate|AWaveWithin|TheGateRuleStill)' ./internal/lanetime` |
