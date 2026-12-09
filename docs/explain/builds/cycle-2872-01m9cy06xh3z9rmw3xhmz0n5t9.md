# Build Explanation — Cycle 2872

## Build Binding
- Cycle: 2872
- Base SHA: 704f2f5533f8a28164b5f843e99022ed1ac69c6a

## Summary
The verb `cycle-health` now lives at `evolve cycle health`. The old name stays as a hidden alias for one release. It prints one deprecation line on stderr and gives the same stdout and exit code. The cycle also carries the salvaged `loop stop` and `context fill` renames and the shared alias machinery.

## Rationale
The `cycle` verb already routes its sub-verbs. A sub-verb wrapper (`withSubverb`) adds `health` without a second dispatch path. A `Successor` field on the old registration hides it from help and adds the notice. The same two pieces served `loop stop` and `context fill`, so no new mechanism exists.

## Changed Areas
- `go/cmd/evolve/subverb_alias.go` — holds `withSubverb`, `withDeprecationNotice`, the notice text and the help text of the three renamed verbs, including `cycleHealthHelp`.
- `go/cmd/evolve/cmd_cycle.go` — registers `cycle` through `withSubverb("health", ...)`, so `evolve cycle health` runs the existing check.
- `go/cmd/evolve/cmd_cycle_health.go` — sets `Successor: "cycle health"` on the old verb, which hides it and prints the notice.
- `go/cmd/evolve/cmd_loop.go` — routes `loop stop` to the loop-stop verb (salvaged batch).
- `go/cmd/evolve/cmd_loop_stop.go` — marks `loop-stop` as a hidden alias (salvaged batch).
- `go/cmd/evolve/cmd_context.go` — routes `context fill` and changes the `context` summary to `index | open | fill` (salvaged batch).
- `go/cmd/evolve/cmd_contextfillcorrelate.go` — marks `context-fill` as a hidden alias (salvaged batch).
- `go/cmd/evolve/registry.go` — adds the `Successor` field and wraps each registration in `withDeprecationNotice`.
- `go/cmd/evolve/help.go` — skips verbs with a successor in the verb list.
- `go/cmd/evolve/cmd_cli_lint.go` — keeps hidden aliases out of the lint input.
- `go/cmd/evolve/testdata/help_golden.txt` — drops the `loop-stop`, `cycle-health` and `context-fill` rows from the listing and updates the `context` summary.
- `go/.cli-lint-baseline.json` — removes the CD-04 entries of `loop-stop`, `context-fill` and `cycle-health`.
- `CHANGELOG.md` — adds one alias line with its new path for each of `loop-stop`, `context-fill` and `cycle-health`, plus the notice and lint lines.
- `docs/reference/evolve-commands.md` — documents `evolve cycle health` and drops the proposed-not-built note.
- `.evolve/evals/cli-conformance-c2-rename-batches.md` — the eval of this batch.
- `.evolve/evals/subcommand-deprecated-notice.md` — the eval of the notice contract, reworded.
- `go/acs/cycle2872/predicates_test.go` — the 14 predicates of this cycle.
- `go/cmd/evolve/subverb_alias_test.go` — unit tests of the routing; the top-level test now calls `t.Parallel()`.
- `go/cmd/evolve/help_test.go` — help tests follow the hidden alias.
- `go/cmd/evolve/help_verbs_test.go` — verb help tests follow the hidden alias.
- `docs/private/research/archived-2026-12-09/superseded-predicate-packages/cycle2835/predicates_test.go` — archive of the superseded predicates of cycle 2835.
- `docs/private/research/archived-2026-12-09/unshipped-build-explanations/cycle-2835-01m97jq3aaebh4vtg0cxna9dvq.md` — archive of the unshipped explanation of cycle 2835.

## Design Decisions
Reuse of `withSubverb` and `Successor` keeps one alias design. The alias is not a copy of the verb. Rejected: a second registry of aliases, because the `Successor` field already carries hide and notice.

## Verification
The 14 predicates of cycle 2872 pass with `go test -tags acs ./acs/cycle2872/`. The parallel-default guard of `cmd/evolve` passes. The help golden matches.

## Compatibility
Scripts that call `evolve cycle-health` keep working for one release. Stdout and exit codes do not change. Stderr gains one line.

## Limitations
The alias goes in the next release. The error prefixes inside `runCycleHealth` still read `evolve cycle-health`.
