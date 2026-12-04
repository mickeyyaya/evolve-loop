---
score_cap:
  - criterion: "A red tier record keeps the message line of a failed test that sits in the middle of a long output"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2767_001|TestC2767_002|TestC2767_003' ./acs/cycle2767"
  - criterion: "The cap of 4096 bytes still bounds the record when many tests fail with long messages"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2767_004' ./acs/cycle2767"
  - criterion: "evolve integration batch prints the message of each red test of a red local tier"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2767_005' ./acs/cycle2767"
---

# Eval: the local-CI record keeps the failure messages of a red tier

> The local-CI record kept the `--- FAIL` line of a red tier but dropped the indented message lines under it, so a red batch could not be diagnosed. This eval pins three facts: the record keeps each message, the cap of 4096 bytes still bounds the record, and `evolve integration batch` prints each message.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| message-kept | The message under a failed test, from the middle of a long output, is in the record | 4/10 | `go test -tags acs -run 'TestC2767_001\|TestC2767_002\|TestC2767_003' ./acs/cycle2767` |
| cap-bounded | The record stays at most 4096 bytes when the failures fill the cap | 5/10 | `go test -tags acs -run TestC2767_004 ./acs/cycle2767` |
| batch-prints | The batch command prints the message of each red test | 4/10 | `go test -tags acs -run TestC2767_005 ./acs/cycle2767` |
