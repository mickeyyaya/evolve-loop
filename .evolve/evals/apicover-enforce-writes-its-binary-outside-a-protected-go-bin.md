---
score_cap:
  - criterion: "make apicover and make apicover-check write no file under BIN_DIR"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2864_001|TestC2864_004' ./acs/cycle2864"
  - criterion: "make apicover-check passes when BIN_DIR cannot be written"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run TestC2864_002 ./acs/cycle2864"
  - criterion: "make apicover-enforce passes when BIN_DIR is a link to an unwritable path"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run TestC2864_003 ./acs/cycle2864"
  - criterion: "apicover-check still fails on false-green exports"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2864_005 ./acs/cycle2864"
---

# Eval: apicover targets write no file under BIN_DIR

> Pins that the apicover targets keep the helper binary and the package list out of BIN_DIR, which is a protected link in a dev worktree. Source: cycle 2864 inbox item apicover-enforce-writes-its-binary-outside-a-protected-go-bin.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| plan-clean | apicover and apicover-check plans name no BIN_DIR path | 7/10 | `go test -tags acs -run 'TestC2864_001\|TestC2864_004' ./acs/cycle2864` |
| unwritable-bin | apicover-check passes with an unwritable BIN_DIR | 8/10 | `go test -tags acs -run TestC2864_002 ./acs/cycle2864` |
| linked-bin | apicover-enforce passes with a linked BIN_DIR | 8/10 | `go test -tags acs -run TestC2864_003 ./acs/cycle2864` |
| still-enforces | false-green exports still fail the check | 6/10 | `go test -tags acs -run TestC2864_005 ./acs/cycle2864` |
