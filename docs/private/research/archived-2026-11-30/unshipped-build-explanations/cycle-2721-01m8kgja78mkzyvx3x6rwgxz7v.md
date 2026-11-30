# Build Explanation — Cycle 2721

## Build Binding
- Cycle: 2721
- Base SHA: ade3651237b4410d3d4a277c3f109f62885a7e81

## Summary
The wave latency check no longer counts the ship phase as host gate time. A ship span has no model call, so the whole span was host time, and one long ship breached the 25% ceiling alone.

## Rationale
The gate share measures time that the host spends between model calls inside the build lane. Ship is a wait for the integration queue, not a gate. The fix removes the ship phase from the gate numerator. Its time stays in the denominator. A long ship can dilute the share, but it cannot raise it.

## Changed Areas
- `go/internal/lanetime/check.go` — the gate sum skips the `ship` phase, and its lock wait no longer discounts the other phases.

## Design Decisions
The ship phase name is one constant in the check. The lock wait share still reports all lock wait, so the report is unchanged.

## Verification
Three lanetime tests and five ACS predicates cover three cases. A ship wait gives no breach. A build host breach beside a ship span still breaches. A ship lock wait does not discount the build.

## Compatibility
The verdict fields and the bounds are unchanged. Waves without a ship span give the same result as before.

## Limitations
Host work inside ship that is a real gate, if any appears, is not counted.
