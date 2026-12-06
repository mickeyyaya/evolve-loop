---
score_cap:
  - criterion: "evolve issue check fails a confirmed cause with no stored proof"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2809_001_AConfirmedCauseWithNoProofFails ./acs/cycle2809"
  - criterion: "evolve issue check fails a cause with no ruled-out alternative"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2809_004_ACauseWithNoRuledOutAlternativeFails ./acs/cycle2809"
  - criterion: "evolve issue prove stores three red, green, red runs with their digests and confirms the cause"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run TestC2809_002_RedFirstStoresThreeRunsWithTheirDigests ./acs/cycle2809"
  - criterion: "a green run before the fix keeps the cause a hypothesis"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2809_003_AGreenRunBeforeTheFixKeepsTheHypothesis ./acs/cycle2809"
  - criterion: "evolve issue prove starts no run until it holds the host verification lock"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2809_005_TheProveVerbStartsNoRunUntilItHoldsTheVerificationLock ./acs/cycle2809"
  - criterion: "the four named unit tests exist and pass"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2809_007_TheNamedTestsExistAndPass ./acs/cycle2809"
---

# Eval: intervention proof of a cause (I18)

> Pins the contract of the cause status and of `evolve issue prove`. A cause is
> confirmed only with a stored red-first proof (ADR-0175 decisions 7 to 10, plan
> D32). The source is cycle 2809 and the wave 194 retrospective, where a cause
> had only prose proof.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| check-proof | confirmed cause with no proof fails | 5/10 | `TestC2809_001_AConfirmedCauseWithNoProofFails` |
| check-ruled-out | cause with no ruled-out alternative fails | 6/10 | `TestC2809_004_ACauseWithNoRuledOutAlternativeFails` |
| prove-red-first | three runs with digests, cause confirmed | 4/10 | `TestC2809_002_RedFirstStoresThreeRunsWithTheirDigests` |
| prove-green-first | green before the fix keeps the hypothesis | 6/10 | `TestC2809_003_AGreenRunBeforeTheFixKeepsTheHypothesis` |
| prove-lock | no run before the lock is held | 5/10 | `TestC2809_005_TheProveVerbStartsNoRunUntilItHoldsTheVerificationLock` |
| named-tests | the four named unit tests pass | 6/10 | `TestC2809_007_TheNamedTestsExistAndPass` |
