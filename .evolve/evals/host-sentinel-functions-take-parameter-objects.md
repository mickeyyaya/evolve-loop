---
score_cap:
  - criterion: "No named host sentinel function takes a bool flag argument"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2879_001|TestC2879_003' ./acs/cycle2879"
  - criterion: "No named host sentinel function takes more than three parameters"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2879_002' ./acs/cycle2879"
  - criterion: "The hostsentinel, fleet and cmd/evolve sentinel tests still pass by name"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2879_005|TestC2879_006|TestC2879_007|TestC2879_008' ./acs/cycle2879"
---

# Eval: host sentinel functions take parameter objects

> Pins the clean-code refactor of the in-loop host sentinel (round-3 architecture review finding H1, inbox item host-sentinel-functions-take-parameter-objects, cycle 2879). The signature checks parse the Go source, so a magic string cannot satisfy them. The preservation checks run the named existing tests, so a behaviour change goes red.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| flag-arguments | observe, read and gcRun.cancellable carry no bool flag | 6/10 | `go test -tags acs -run 'TestC2879_001\|TestC2879_003' ./acs/cycle2879` |
| parameter-width | emit, due, decideHold, decideRelease, rollingPool take at most three parameters | 6/10 | `go test -tags acs -run TestC2879_002 ./acs/cycle2879` |
| behaviour-preserved | the named sentinel, decide, pool and mid-wave tests pass | 7/10 | `go test -tags acs -run 'TestC2879_00[5-8]' ./acs/cycle2879` |
