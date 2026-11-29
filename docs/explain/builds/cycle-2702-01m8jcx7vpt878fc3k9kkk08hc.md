# Build Explanation — Cycle 2702

## Build Binding
- Cycle: 2702
- Base SHA: 4b3f76dd1044a27b3f64ce7e4a74b882ab76daed

## Summary
The `cli-routing` help and registry summary now name the four subverbs that write `policy.json`. The old summary closed with "(read-only)" although `init`, `set`, `unset` and `migrate` write.

## Rationale
An operator who reads "read-only" can run a writing subverb by mistake. The smallest fix is to change two strings and keep one home for the usage text.

## Changed Areas
- `go/cmd/evolve/cmd_cli_routing.go` — the usage constant now says that `init`, `set`, `unset` and `migrate` write `policy.json`, and that `show`, `check` and `explain` are read-only. The help output and each usage error reuse this constant.
- `go/cmd/evolve/registry.go` — the registry summary replaces the blanket "(read-only)" claim with the read-only readers and the `policy.json` writers.
- `go/cmd/evolve/registry_cli_routing_writers_test.go` — tests check the summary, the absence of a blanket claim, and the help line.
- `go/acs/cycle2702/predicates_test.go` — the cycle predicates check the built binary help and run the registry tests.
- `.evolve/evals/cli-routing-help-claims-read-only.md` — the eval graders of the task.

## Design Decisions
The writing subverbs are named in the existing usage constant, so no second copy of the help text exists. A feature flag or a new help generator was rejected, because two strings are enough.

## Verification
`go test -count=1 -run Registry ./cmd/evolve` and `go test -tags acs ./acs/cycle2702` pass. The ACS suite for cycle 2702 reports green=265 red=0.

## Compatibility
Each subverb, flag and exit code is unchanged. Only help and summary text change.

## Limitations
The test names only the `cli-routing` verb. Other verbs with a writing subverb need their own entry in the test table.
