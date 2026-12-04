---
score_cap:
  - criterion: "A fence whose info string only contains bash (bashful, notbash) is not a bash fence"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2777_001_' ./acs/cycle2777"
  - criterion: "A shorter fence inside a longer fence does not close it, and a grader quoted inside it is not an eval command"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2777_00[23]_' ./acs/cycle2777"
  - criterion: "A local that shadows a package const is not resolved to the const by the flaky lint"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2777_004_' ./acs/cycle2777"
  - criterion: "The evalqualitycheck package suite stays green"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 ./internal/evalqualitycheck"
---

# Eval: evalqualitycheck fence parsing and const shadowing

> Pins two defects in `go/internal/evalqualitycheck` found by comment-reduction batch 26:
> `scanBashCommands` took any fence line containing `bash` for a bash fence and toggled on every
> triple-backtick line, and the flaky lint resolved a local variable as the package const of the same name.
> Source incident: inbox item `evalqualitycheck-fence-and-shadowing`, cycle 2777.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| info-string | `bashful` is not bash | 6/10 | `TestC2777_001_*` |
| fence-length | a 3-backtick line does not close a 4-backtick fence | 6/10 | `TestC2777_002_*`, `TestC2777_003_*` |
| shadowing | a local is not the package const | 6/10 | `TestC2777_004_*` |
| package-suite | the package tests stay green | 7/10 | `go test ./internal/evalqualitycheck` |
