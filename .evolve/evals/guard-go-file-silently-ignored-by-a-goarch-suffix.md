---
score_cap:
  - criterion: "The IgnoredGoFiles guard fails on a fixture module holding untagged foo_arm_test.go and names the file"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2749_001' ./acs/cycle2749"
  - criterion: "The guard passes on a fixture whose ignored files all carry a //go:build line"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2749_002' ./acs/cycle2749"
  - criterion: "The guard passes on the real tree with the Linux-only files allowlisted as data"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2749_003' ./acs/cycle2749"
  - criterion: "The guard test sits in a package of repocontract.Packages(), the pack the commit gate runs"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2749_004' ./acs/cycle2749"
---

# Eval: Guard against a Go file silently dropped by a GOOS or GOARCH suffix

> Pins a whole-tree guard in go/internal/repocontract. Go reads a file name that ends in a GOARCH or GOOS
> word (_arm, _wasm, _ios) as a build constraint, so the file never compiles and go test prints no tests to
> run. Source incident: eval slice P0b added go/internal/cyclestate/experiment_arm_test.go, which never
> built; the code reviewer caught it (cycle 2749 inbox record).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| fixture-fails | untagged foo_arm_test.go is named and fails the guard | 4/10 | `go test -tags acs -run TestC2749_001 ./acs/cycle2749` |
| fixture-passes | tagged ignored files pass | 5/10 | `go test -tags acs -run TestC2749_002 ./acs/cycle2749` |
| real-tree | real tree passes with allowlist data | 6/10 | `go test -tags acs -run TestC2749_003 ./acs/cycle2749` |
| pack | guard test is listed in the pack package | 6/10 | `go test -tags acs -run TestC2749_004 ./acs/cycle2749` |
