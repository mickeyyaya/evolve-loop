---
score_cap:
  - criterion: "the idle-pane assertion of the foreground test waits for sh, so a first read of bash does not fail it"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2771_001 ./acs/cycle2771"
  - criterion: "the foreground test passes 200 of 200 in a cover run under load, three rounds in a row"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2771_002 ./acs/cycle2771"
---

# Eval: faketmux foreground test waits for the shell

> Pins that `TestRun_DisplayMessageNamesTheForegroundProgramOfThePane` does not read `pane_current_command` once while the pane is unsettled. Source incident: inbox item faketmux-foreground-test-flakes-in-batches (cover-strict tier of local batches 18 and 20). The red message, reproduced in cycle 2771 with the cover binary under 12 busy loops (5 of 6 runs of 200): `faketmux_test.go:186: an idle pane runs "bash\n", want the shell sh`.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| injected-first-read | a first read of bash is retried until sh | 6/10 | `go test -tags acs -run TestC2771_001 ./acs/cycle2771` |
| cover-load-stress | 200 of 200 per round, 3 rounds, `-cover -covermode=atomic`, busy loops | 7/10 | `go test -tags acs -run TestC2771_002 ./acs/cycle2771` |
