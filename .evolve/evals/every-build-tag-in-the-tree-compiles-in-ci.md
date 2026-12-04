---
score_cap:
  - criterion: "go vet -tags spike ./cmd/evolve/ compiles the spike-tagged advisor test"
    max_if_missing: 5
    evidence: "cd go && go vet -tags spike ./cmd/evolve/"
  - criterion: "Build tag sets are derived from the //go:build lines of the source files"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2768_00[2-5]' ./acs/cycle2768"
  - criterion: "A broken tag-gated file makes the vettags command fail while plain go vet stays green"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2768_00[6-8]|TestC2768_010' ./acs/cycle2768"
  - criterion: "The lint job of go.yml runs the vettags command as a hard-fail step"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2768_009 ./acs/cycle2768"
---

# Eval: every build tag in the tree compiles in CI

> Pins three facts. The spike-tagged advisor test compiles. The tag sets that CI vets come from the
> source files. A broken tag-gated file fails the step. Source incident: cycle 2730, where
> `go/cmd/evolve/spike_advisor_live_test.go` passed two arguments to `config.Load` after its
> signature changed, and no CI job built the `spike` tag.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| spike-compiles | the spike tag vets clean | 5/10 | `go vet -tags spike ./cmd/evolve/` |
| derived-not-listed | tag sets come from source | 6/10 | `TestC2768_002` to `TestC2768_005` |
| broken-file-fails | a broken gated file fails the step | 7/10 | `TestC2768_006` to `TestC2768_008`, `TestC2768_010` |
| ci-wired | the lint job runs the command | 6/10 | `TestC2768_009` |
