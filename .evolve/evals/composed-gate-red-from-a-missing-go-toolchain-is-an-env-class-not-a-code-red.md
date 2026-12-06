---
score_cap:
  - criterion: "A composed gate whose output is only a missing go tool is classed env, not red"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestComposedGateEnv_ClassOfAFailedGateSetIsDecidedByItsOutputTail$' ./internal/core"
  - criterion: "An env red re-runs the gates once, then stops with the class named and no re-audit"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestComposedGateEnv_(IdentityCarry|ScopedCarry)(Retries|SecondEnv)' ./internal/core"
  - criterion: "A real compile error stays a real red on both carry paths"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestComposedGateEnv_(IdentityCarryRealCompileError|ScopedCarryRealCompileError)' ./internal/core"
  - criterion: "The shadow record carries gate_class (the scorer change is a console follow-up)"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestComposedGateEnv_(ShadowRecord|AGreenShadow)' ./internal/core"
  - criterion: "An env-classed optimistic failure is not counted in optimistic_failures"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestMeasureFacts_An(OptimisticFailureOfAnEnvGate|EnvFailureDoesNotHide)' ./internal/wave && go test -count=1 -run '^TestWatchOptimisticAdmission_A(nEnvDecline|RealDecline)' ./cmd/evolve"
---

# Eval: a missing go toolchain is an env class, not a code red

> Pins the class split of a failed composed gate set into env, real and timeout. Source incident: cycle 2780, where a host Go upgrade removed the toolchain under a running wave. Every gate failed with `fork/exec .../compile: no such file or directory`. The shadow record scored a red, the window held 1601 s, and wave 198 counted an optimistic failure that no code caused.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| env-class | A missing go tool alone is env; a real compile error, a failing test and a mixed tail stay red | 6/10 | `go test -run TestComposedGateEnv_ClassOf ./internal/core` |
| retry-once | One env red re-runs once; the second env parks the lane with the class named | 7/10 | `go test -run TestComposedGateEnv_(IdentityCarry\|ScopedCarry)(Retries\|SecondEnv) ./internal/core` |
| real-stays-real | A real compile error is never re-run and never parked | 7/10 | `go test -run TestComposedGateEnv_(IdentityCarry\|ScopedCarry)RealCompileError ./internal/core` |
| shadow-class | The shadow record names gate_class | 5/10 | `go test -run TestComposedGateEnv_ShadowRecord ./internal/core` |
| optimistic-count | An env-classed failure adds nothing to optimistic_failures | 6/10 | `go test -run TestMeasureFacts_AnOptimisticFailureOfAnEnvGate ./internal/wave` |
