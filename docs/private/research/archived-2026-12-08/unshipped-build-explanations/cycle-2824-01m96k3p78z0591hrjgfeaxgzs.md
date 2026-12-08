# Build Explanation — Cycle 2824

## Build Binding
- Cycle: 2824
- Base SHA: e5c10a75f6763ef7225993b47143ed0698f4fc61

## Summary
The debugger phase now has a registered deliverable contract. The reviewer also reports each catalog phase that has no contract, once, when it is built.

## Rationale
The debugger had no key in the contract registry. Each debugger run therefore ended in GATE_CONTRACT_FAIL_OPEN and the gate approved any output. A registered JSON contract makes the gate decide. A registration-time report makes the same gap visible for other phases before a run.

## Changed Areas
- `go/internal/phasecontract/contract_registry.go` — registers the debugger contract for `debug-decision.json`, a JSON object with the required key `action`.
- `go/internal/deliverable/reviewer.go` — the three catalog constructors share one builder that reports each catalog phase with no resolvable contract.
- `go/internal/deliverable/gatesignal/reporter.go` — adds the `Unregistered` report and the code `GATE_CONTRACT_UNREGISTERED`, a warning that is not a pass.
- `go/internal/deliverable/gatesignal/reporter_test.go` — tests the new report and its code registration.
- `go/internal/phasecontract/contract_registry_test.go` — raises the whole-registry count from 13 to 14 contracts.
- `go/internal/phasecontract/declared_outputs_projection_test.go` — lists `debugger` in `notInRegistry` alongside the other control phases served outside `phases[]`.
- `go/cmd/evolve/testdata/cli_routing_shipped_routes.golden.json` — adds the debugger phase name; its 50% share bucket shifts from 58 to 49 and moves the default seat from `agy-tmux` to `claude-tmux`.
- `docs/architecture/signal-codes.md` — regenerated signal code table adding `GATE_CONTRACT_UNREGISTERED`.

## Design Decisions
Only `action` is required, so the legacy `reasoning` alias and the current `rationale` key both pass. The report uses the config-warning kind, so consumers do not read it as a gate pass or a block.

## Verification
The cycle 2824 ACS suite, `internal/phasecontract`, `internal/deliverable`, `internal/deliverable/gatesignal`, `TestRecoveryTarget` in `internal/core`, and `TestCLIRoutingShow_EveryShippedProfileKeepsItsResolvedRoute` pass.

## Compatibility
Other phase contracts and the reviewer constructor signatures do not change.

## Limitations
A catalog phase that needs no contract is still reported until it declares one.
