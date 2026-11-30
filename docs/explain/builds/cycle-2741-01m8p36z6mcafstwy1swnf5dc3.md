# Build Explanation — Cycle 2741

## Build Binding
- Cycle: 2741
- Base SHA: 0176c6e2ceb75907a4c11aaad1f7e6769cb473ed

## Summary
A wave latency breach now names the phase with the largest host gate time. Before, the reason gave only a ratio.

## Rationale
A breach that names no phase does not say where the time went. The check already sums the gate time of each phase after the lock wait. The fix keeps the phase with the largest net value and adds it to the reason.

## Changed Areas
- `go/internal/lanetime/check.go` — the gate loop tracks the phase with the largest net gate time, and the breach reason names it.
- `go/internal/lanetime/check_cause_test.go` — four regression tests for the named phase, the lock wait, an ok wave and the unchanged breach rule.

## Design Decisions
The ship phase stays out of the gate sum. The breach rule and the bounds do not change. Only the reason text grows.

## Verification
Four lanetime tests and five ACS predicates cover the cases. The predicates run `evolve wave latency --check` through the real CLI.

## Compatibility
The verdict fields and the bounds are unchanged. An ok wave has no reason.

## Limitations
The reason names one phase. Two phases with equal gate time name the first one in phase order.

This change does not clear the live breach. Wave 194 stays about 32.6% above the 25% ceiling. The cause is the speed of the host verify gates, which is outside this change. The change only names the phase, so the inbox item stays open until the gate speed is fixed.
