---
score_cap:
  - criterion: "The help output of every verb equals the golden output captured before the move"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestHelpOutputIsUnchangedWhenVerbsRegisterThemselves$' ./cmd/evolve"
  - criterion: "A new verb registers from its own file and registry.go holds no subcommand rows"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2829_002' ./acs/cycle2829"
  - criterion: "The golden fails when a verb is added without refreshing it"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2829_003' ./acs/cycle2829"
---

# Eval: cmd/evolve verbs register themselves

> Pins plan K2 of admission-cmd-evolve-cell: each verb adds its own row through `registerVerb` in an `init()`, so a new verb needs no edit to `go/cmd/evolve/registry.go`. The help golden at `go/cmd/evolve/testdata/help_golden.txt` (top-level help, every verb help, every alias) was captured from the table before the move. Source: cycle 2829.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| help-golden | Help and alias surface unchanged | 4/10 | `go test -run TestHelpOutputIsUnchangedWhenVerbsRegisterThemselves ./cmd/evolve` |
| no-registry-edit | New verb needs no registry.go edit | 5/10 | `go test -tags acs -run TestC2829_002 ./acs/cycle2829` |
| golden-not-tautological | Golden fails on drift | 6/10 | `go test -tags acs -run TestC2829_003 ./acs/cycle2829` |
