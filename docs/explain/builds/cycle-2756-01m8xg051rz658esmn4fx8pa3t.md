# Build Explanation — Cycle 2756

## Build Binding
- Cycle: 2756
- Base SHA: d27b15aec4c9906782915eaaaafbce4978908389

## Summary
Each registered verb now answers `--help` and `-h` as its first argument. It prints its name, summary and subverbs to stdout, exits 0 and does not run the verb.

## Rationale
Before this change, 178 verb-flag runs failed. Verbs such as `rebuild` and `doctor` ran their real work, or exited non-zero, when given `--help`. One wrapper over the registry fixes all verbs in one place. It stays in non-protected files, because cycle 2735 failed on the protected `dispatch_gate.go`.

## Changed Areas
- `go/cmd/evolve/registry.go` — adds the `Subverbs` and `Help` fields, wraps the verb table with `withVerbHelp`, and lists the subverbs of ten verbs.
- `go/cmd/evolve/help.go` — adds `renderVerbHelp` and `withVerbHelp`, which answer a leading help flag before the verb runs.
- `go/cmd/evolve/parallel_serial_tests_test.go` — lists the five new in-package help tests as serial, because they change HOME, PATH and the working directory.
- `go/cmd/evolve/help_verbs_test.go` — table tests over the registry for help exit code, name and subverbs.
- `go/acs/cycle2756/predicates_test.go` — predicates that build the real binary and check the same contract.
- `.evolve/evals/evolve-help-lists-every-verb.md` — eval graders for the task.

## Design Decisions
The wrapper acts only on a leading help flag. A flag after a subverb, such as `inbox list --help`, still goes to the verb. A verb with richer help of its own (`docs`) sets `Help`, so its text is kept. The guard subverbs come from `guardcmd.Names`, the one existing home.

## Verification
The in-package help tests, the `docs` tests and the parallel-default test pass. The seven cycle predicates pass, and the ACS suite reports red=0.

## Compatibility
Verbs that printed their own flag help on a leading `--help` now print the generic verb help. An unknown verb with `--help` still fails with exit 2.

## Limitations
The dispatch gate runs before the verb, so a class D verb is refused at the enforce stage with no credential before help can print.
