---
score_cap:
  - criterion: "GoTestEnv drops credential-named variables and keeps PATH, HOME and GOFLAGS"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run TestC2840_002 ./acs/cycle2840"
  - criterion: "A child started by acsrunner.RunIn receives no credential-named variable"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run TestC2840_003 ./acs/cycle2840"
  - criterion: "The env print guard refuses a whole environment in a test message"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestNoTestPrintsAWholeProcessEnvironment|TestEnvironmentPrintSites_' ./test/structure"
  - criterion: "The integration harness environment carries no credential-named variable"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2840_004 ./acs/cycle2840"
---

# Eval: test children receive no credential variables of the user shell

> Pins the class fix of the incident of 2026-12-01: a builder test printed a child
> environment that held live API keys. The guard of acceptance 1 landed in
> c9914bd2ee. These entries pin acceptance 2, the allowlist-like projection of the
> test child environment (cycle 2840).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| projection | GoTestEnv drops credential names, keeps toolchain | 3/10 | `go test -tags acs -run TestC2840_002 ./acs/cycle2840` |
| acsrunner-child | RunIn child sees no credential name | 3/10 | `go test -tags acs -run TestC2840_003 ./acs/cycle2840` |
| guard | whole-environment print refused | 6/10 | `go test -run TestNoTestPrintsAWholeProcessEnvironment ./test/structure` |
| integration | CIEnv carries no credential name | 6/10 | `go test -tags acs -run TestC2840_004 ./acs/cycle2840` |
