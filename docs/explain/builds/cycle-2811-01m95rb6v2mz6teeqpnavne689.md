# Build Explanation — Cycle 2811

## Build Binding
- Cycle: 2811
- Base SHA: f951cab33a1e8780c28dc91696d0311af3969c84

## Summary
Composed-tree gate failures from an absent Go toolchain now classify as `env`, re-run once, and park on a repeat `env` fault. The shadow record carries `gate_class`, and `optimistic_failures` ignores `env` failures.

## Rationale
Cycle 2780 failed composed gates during a host Go upgrade because `compile` vanished under an active `go` invocation. Re-running once resolves `go` again from `PATH`. When `env` repeats, parking the lane avoids a spurious re-audit and keeps wave metrics clean.

## Changed Areas
- `go/internal/ciparity/composedgates.go` — adds `IsMissingGoToolchainTail` to detect gate tails that contain only absent Go tool errors.
- `go/internal/ciparity/composedgates_test.go` — tests `IsMissingGoToolchainTail` across Go tool errors, mixed real errors, fixture faults, and empty tails.
- `go/internal/core/composition_carryforward.go` — adds `env` classification in `composedRedClass`, `composedGateClass`, one-shot `retryGateSetOnEnv`, and `gate_class` on declined gate events.
- `go/internal/core/identity_carry_forward.go` — routes `gatesOnIntactTree` through `retryGateSetOnEnv` so identity carry retries once on `env`.
- `go/internal/core/composed_gate_attribution.go` — records `env` parks in `composedPark` and maps them to a transient infra ship error.
- `go/internal/core/identical_rebase_decision.go` — adds `gate_class` to red identical-rebase stage records and omits it on green records.
- `go/internal/signalcenter/registry.go` — adds `env` to the registered outcome list of `HOST_COMPOSED_VERIFY`.
- `go/internal/orchestrator/orchestrator.go` — adds `gate_class` to the field list of `LOOP_ORCH_OPTIMISTIC_ADMISSION_FAILED`.
- `go/internal/orchestrator/reach_holder.go` — copies `gate_class` onto optimistic failure events and lets an `env` event pass without hiding a later real failure.
- `go/internal/orchestrator/reach_holder_test.go` — verifies that an `env` failure does not suppress a later real failure in `RecordOptimisticFailure`.
- `go/internal/wave/measure.go` — skips `LOOP_ORCH_OPTIMISTIC_ADMISSION_FAILED` events whose `gate_class` equals `env` in `countAdmissionKind`.
- `docs/architecture/signal-codes.md` — regenerates the registered signal documentation table for the updated fields and outcome values.

## Design Decisions
Tail inspection checks every non-empty line against Go toolchain `fork/exec` lines and benign Go or Make wrapper lines. A single real compile or test error beside a toolchain error keeps the set in class `real`. Re-running once happens inside `retryGateSetOnEnv`, shared by both carry paths, so shadow stage records emit once after the final outcome.

## Verification
All seven cycle 2811 ACS predicates pass, along with `gofmt`, `go vet`, and unit tests across the changed packages.

## Compatibility
Existing `HOST_COMPOSED_VERIFY`, `ORCHESTRATOR_COMPOSED_GATE_DECLINED`, and `LOOP_ORCH_OPTIMISTIC_ADMISSION_FAILED` fields remain unchanged when `gate_class` is absent. Green identical-rebase records carry no `gate_class` field.

## Limitations
Only Go toolchain errors under `/pkg/tool/` or `/bin/go`, or `make: go: No such file or directory`, classify as `env`.
