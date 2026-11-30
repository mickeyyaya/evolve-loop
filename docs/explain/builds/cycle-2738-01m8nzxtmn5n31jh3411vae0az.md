# Build Explanation — Cycle 2738

## Build Binding
- Cycle: 2738
- Base SHA: 7b8f4384f065b29705fbe77360fee1d64b0d98dd

## Summary
The wave latency check no longer counts the ship phase as host gate time. A ship span has no model call, so the whole span was host time, and one long ship breached the 25% ceiling alone.

## Rationale
The gate share measures time that the host spends between model calls inside the build lane. Ship is a wait for the integration queue, not a gate. The fix removes the ship phase from the gate numerator. Its time stays in the denominator, so a long ship can dilute the share but cannot raise it.

## Changed Areas
- `go/internal/lanetime/check.go` — the gate sum skips the `ship` phase, and a ship lock wait no longer discounts the other phases.
- `go/internal/lanetime/check_shipwait_test.go` — three regression tests for ship wait, build host gates beside a ship span, and lock wait inside ship.

## Design Decisions
The ship phase name is one constant in the check. The lock wait share still reports all lock wait, so the report is unchanged.

## Verification
Three lanetime tests and four ACS predicates cover the cases. The predicates run `evolve wave latency --check` through the real CLI. The ACS suite reports green=266 red=0.

## Compatibility
The verdict fields and the bounds are unchanged. Waves without a ship span give the same result as before.

## Limitations
Host work inside ship that is a real gate, if any appears, is not counted. A wave with real build-floor retake time can still breach, and this change does not hide it.
