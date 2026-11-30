# Build Explanation — Cycle 2740

## Build Binding
- Cycle: 2740
- Base SHA: 7b8f4384f065b29705fbe77360fee1d64b0d98dd

## Summary
A fleet width increase now passes a capacity check. The check reads the host verification lock timeouts of the last wave. It refuses a width that the measure cannot carry.

## Rationale
Wave 185 ran 8 lanes and shipped 0 of 9 cycles, with 88 lock timeouts. Wave 184 had 7 timeouts in 7 cycles. The capacity is the measured width times the bound, divided by the timeouts for each cycle. The bound is in the policy, with a default of 2.

## Changed Areas
- `go/internal/policy/fleet_capacity.go` — adds the capacity measure, the refusal error, `AdmitWidth` and `EnforceFlipChecks`.
- `go/internal/policy/fleet_orchestrator.go` — adds the `capacity` block to the orchestrator policy, validates its keys with the capacity error and reads its bound.
- `go/internal/policy/fleet_capacity_named_test.go` — names the new exports of the policy package in a real assertion.
- `go/cmd/evolve/cmd_wave_capacity.go` — adds the verb `evolve wave capacity --width N`.
- `go/cmd/evolve/cmd_wave.go` — registers the verb and its usage line.
- `docs/plans/fleet-host-adaptive-window-2026-11.md` — names the verb as the precondition of the enforce flip.

## Design Decisions
The policy owns the decision, and the verb only gathers the measure. The measured width is the largest `target` of the lane-launch signals. The timeouts are the `verify-single-flight-unavailable` events of the cycles of the wave. A record with no cycle gives a refusal, because no record proves no capacity. The measure name is a package variable, not a constant, because the cycle predicate compares it with a second constant and `go vet` refuses that pair.

## Verification
The policy tests, the verb tests with the wave 184 and wave 185 fixtures, and the four cycle predicates pass.

## Compatibility
A policy without the `capacity` key uses the default bound. No existing verb or key changes.

## Limitations
The check reads only the latest wave. The enforce flip is a documented precondition and the verb reports it, but no gate runs the verb yet.
