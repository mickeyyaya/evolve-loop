---
score_cap:
  - criterion: "The top-level help lists every registered verb once, through the real binary"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_001_TheTopLevelHelpListsEveryRegisteredVerbOnce$' ./acs/cycle2756"
  - criterion: "A registry table test fails when a registered verb has no top-level help entry"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_002_TheTopLevelHelpGuardNamesTheInPackageTableTests$' ./acs/cycle2756"
  - criterion: "Every registered verb exits 0 on --help and -h and prints its name"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_003_EveryRegisteredVerbExitsZeroOnHelpAndOnDashH$' ./acs/cycle2756"
  - criterion: "A verb with subverbs prints them on --help and -h"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_004_AVerbWithSubverbsPrintsThemOnHelpAndOnDashH$' ./acs/cycle2756"
  - criterion: "An unknown verb with --help still fails non-zero"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_005_AnUnknownVerbStillFailsOnHelpAndPrintsNoVerbHelp$' ./acs/cycle2756"
  - criterion: "Help on a verb returns before the verb runs"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_006_HelpOnAVerbNeverRunsTheVerb$' ./acs/cycle2756"
  - criterion: "The in-package table tests over the registry pass"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2756_007_TheInPackageTableTestsOverTheRegistryPass$' ./acs/cycle2756"
---

# Eval: evolve --help lists every registered verb and every verb answers --help

> Pins the help contract of the evolve binary: the top-level help lists every
> registered verb once, and each verb exits 0 and prints its name and subverbs on
> --help and -h without running the verb. Source incident: inbox item
> evolve-help-lists-every-verb; the cycle 2735 attempt failed at tdd review on a
> protected path, and this cycle 2756 attempt keeps the fix inside registry.go.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| top-level-entry | every verb listed once | 6/10 | `go test -tags acs -run TestC2756_001 ./acs/cycle2756` |
| table-guard | registry table test exists | 6/10 | `go test -tags acs -run TestC2756_002 ./acs/cycle2756` |
| help-exit | --help and -h exit 0 for every verb | 4/10 | `go test -tags acs -run TestC2756_003 ./acs/cycle2756` |
| subverbs | subverbs are printed | 5/10 | `go test -tags acs -run TestC2756_004 ./acs/cycle2756` |
| unknown-verb | unknown verb still fails | 6/10 | `go test -tags acs -run TestC2756_005 ./acs/cycle2756` |
| no-run | help never runs the verb | 5/10 | `go test -tags acs -run TestC2756_006 ./acs/cycle2756` |
| in-package | table tests pass | 6/10 | `go test -tags acs -run TestC2756_007 ./acs/cycle2756` |
