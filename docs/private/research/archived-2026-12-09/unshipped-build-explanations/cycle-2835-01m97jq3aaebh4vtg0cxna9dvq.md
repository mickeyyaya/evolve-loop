# Build Explanation — Cycle 2835

## Build Binding
- Cycle: 2835
- Base SHA: ddbf4b1169a2b77ee6199bec41e77bc4857cc7e7

## Summary
The verbs `loop-stop` and `context-fill` move to `loop stop` and `context fill`. Each old name stays as a hidden alias for one release and prints one deprecation line on stderr.

## Rationale
The CLI design policy bans hyphenated noun-verb names. A new `Successor` field on a verb marks a hidden alias. The registry wraps the alias so that it prints the notice before it runs the verb. Stdout and the exit code stay the same as the new verb.

## Changed Areas
- `go/cmd/evolve/registry.go` — adds the `Successor` field and wraps each alias with the notice, also when the run fails.
- `go/cmd/evolve/subverb_alias.go` — adds the notice text, the help text of both new paths and `withSubverb`, which routes a sub-verb to its run function.
- `go/cmd/evolve/help.go` — leaves hidden aliases out of the verb list and its column width.
- `go/cmd/evolve/cmd_loop.go` — routes `loop stop` to the stop run function.
- `go/cmd/evolve/cmd_context.go` — routes `context fill` to the correlate run function.
- `go/cmd/evolve/cmd_loop_stop.go` — marks `loop-stop` as an alias of `loop stop`.
- `go/cmd/evolve/cmd_contextfillcorrelate.go` — marks `context-fill` as an alias of `context fill`.
- `go/cmd/evolve/cmd_cli_lint.go` — leaves hidden aliases out of the lint input.
- `go/.cli-lint-baseline.json` — removes the two baseline entries of the renamed verbs.
- `go/cmd/evolve/testdata/help_golden.txt` — drops the two alias rows from the top-level help.
- `go/cmd/evolve/help_test.go` — expects a hidden alias to be listed zero times, and names another verb in the lint report test.
- `go/cmd/evolve/help_verbs_test.go` — expects the top-level help not to list a hidden alias.
- `docs/reference/evolve-commands.md` — documents the new paths under `loop` and `context` and removes the two alias entries.
- `CHANGELOG.md` — names each hidden alias with its new path.
- `go/acs/cycle2835/predicates_test.go` — the acceptance predicates of this cycle.
- `.evolve/evals/subcommand-deprecated-notice.md` — the eval of this cycle.

## Design Decisions
One data field selects the behavior, so no feature flag exists. The alias keeps its original run function, so its behavior cannot drift from the new path. Rejected: a second registry for aliases, because `lookupCommand` already resolves a name.

## Verification
The 12 predicates of cycle 2835 pass. The help, lint and agent class tests pass.

## Compatibility
Each old name works for one release with the same stdout and exit code. Only stderr gains one line.

## Limitations
The aliases go in the next release. The batches that rename other verbs follow in later cycles.
