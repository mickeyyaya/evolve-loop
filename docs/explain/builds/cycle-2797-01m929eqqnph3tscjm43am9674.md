# Build Explanation — Cycle 2797

## Build Binding
- Cycle: 2797
- Base SHA: 8ec0b8b47abfe3150d778ec07e4a0b88470f0807

## Summary
Eight evolve verbs that no script, workflow, skill or agent calls left the command registry, the command reference and the lint baseline. A new audit table records the callers of all 36 dead-verb candidates.

## Rationale
The reference page listed 36 possible dead verbs from a search of the docs. The search did not prove that a verb has no caller. The audit table now holds one row for each candidate, with the file and line of each caller in each tree. A verb retires only when no tree calls it and its target is gone or replaced. A verb with no caller but a live target stays, because a person can still run it.

## Changed Areas
- `go/cmd/evolve/registry.go` — drops the registry line of each of the eight retired verbs, so the binary answers unknown command for them.
- `docs/reference/evolve-commands.md` — adds the 36-row caller audit to section 5.2 and removes the entry and the map row of each retired verb. It also corrects the counts that named them.
- `go/.cli-lint-baseline.json` — drops the eight baseline rows of the retired verbs, because the baseline only shrinks and a stale row fails the lint.
- `go/cmd/evolve/cmd_bedrock.go` — deleted. Its Run function served a retired verb and no test called it, so the `unused` lint rule flagged it once the registry line was gone.
- `go/cmd/evolve/cmd_cycle_simulator.go` — deleted for the same reason: the Run function of the retired `cycle-simulator` verb had no caller left.
- `go/cmd/evolve/cmd_detect_nested.go` — deleted for the same reason: the Run function of the retired `detect-nested-claude` verb had no caller left.
- `go/acs/cycle2797/predicates_test.go` — the TDD predicates that pin the audit table, the retirement and the lint result.
- `.evolve/evals/cli-conformance-c5-retire-dead-verbs.md` — the eval file that caps the score for each missing criterion.

## Design Decisions
The three Run files with no test caller (`cmd_bedrock.go`, `cmd_cycle_simulator.go`, `cmd_detect_nested.go`) are deleted, because the `unused` lint rule flags them. The other Run functions and the backing packages of the retired verbs stay in this change. The registry is the only surface that makes a verb reachable, so removing its line retires the verb for every user. Deleting the packages needs a separate apicover and architecture-page pass and has its own risk. The follow-up is recorded in the build report.
`commit-prefix-gate` and `preflight-environment` stay because their code is in a protected path.

## Verification
The 12 predicates of cycle 2797 pass. They compare the audit columns to an independent scan of the call trees, run the built binary on each retired verb, and run `evolve cli lint`. The registry, help and lint suites also pass.

## Compatibility
No verb outside the candidate list changed. Each kept candidate still answers `--help`. A retired verb now exits 2 with unknown command.

## Limitations
The Run files of the other four retired verbs and the backing packages remain as code that only tests call. The go/ column of the audit lists only hint strings, because the audit found no Go code that starts a candidate as a command.
