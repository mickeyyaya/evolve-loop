# internal/cli/clilint

> The policy is [cli-design.md](../../conventions/cli-design.md) §10. The plan is [cli-conformance-2026-11.md](../../plans/cli-conformance-2026-11.md), component CC-1.

## Purpose

`internal/cli/clilint` checks the verb registry, the text of `evolve --help` and the command reference. It runs behind `evolve cli lint`. The package holds no registry of its own, so it cannot import the `evolve` command package.

## Design

- `Lint(Input)` takes the verbs (name and summary), the help text, the text of `docs/reference/evolve-commands.md` and the baseline. It returns one `Report`.
- A finding has a rule, a verb, a message, a fix and a `Baselined` flag. The report holds one finding for each rule and verb pair, sorted by rule and then by verb.
- The rules are CD-04, CD-20, CD-30, CD-31, CD-35 and `ref-drift`.
- CD-04 flags a hyphen in a name. CD-20 flags a single-dash flag in the help. CD-30 flags a verb that the help does not list.
- CD-31 flags a help group that the build history names. CD-35 flags a summary of more than 80 characters.
- `ref-drift` fires for a registry verb that lacks a `#### \`verb\`` entry or a command map row. It also fires for an entry or a row of a verb that the registry does not hold.
- The baseline is `go/.cli-lint-baseline.json`. A finding in the baseline is `Baselined` and does not fail the lint. A baseline entry that matches no finding becomes a `baseline-stale` finding. Thus the baseline can only shrink.
- `LoadBaseline` reads the file. An absent file is an empty baseline. A file that is not valid JSON is an error.

## Invariants

- A clean input gives an empty list of findings, never `nil` (`TestLint_ACleanInputHasNoFinding`).
- The summary limit counts characters, not bytes (`TestLint_ASummaryOfExactlyTheLimitPasses`).
- Drift is new in both directions (`TestLint_DriftIsNewInBothDirections`).
- A stale baseline entry fails the lint (`TestLint_TheBaselineMarksAFindingAndAStaleEntryFails`).

## Callers

`go/cmd/evolve/cmd_cli_lint.go` builds the `Input` from the registry and prints the report. `evolve cli lint --json` prints `{"findings": [...]}`. Exit 0 means no new finding, 1 a new finding, 2 an unreadable file, 10 usage.

The agent class of `cli lint` is still the default class D. Its row in `internal/agentclass/table.go` and in [cli-contract.md](../cli-contract.md) needs a console change, because that path is protected.
