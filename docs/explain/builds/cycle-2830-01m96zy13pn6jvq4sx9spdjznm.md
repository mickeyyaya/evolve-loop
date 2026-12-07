# Build Explanation — Cycle 2830

## Build Binding
- Cycle: 2830
- Base SHA: 45662f340a755776532b29d4e58c47341c578e3b

## Summary
The failure closeout tracks pre-build failures by cause across distinct inbox items inside a cycle window. When the count hits the threshold, it skips quarantine and emits one signal.

## Rationale
Evaluating the window from item stamps and the closeout cycle number avoids stale `state.json` dependencies and keeps `inboxmover` free of policy dependencies.

## Changed Areas
- `docs/architecture/signal-codes.md` — documents the new `INBOX_PREBUILD_BRAKE` signal code so the generated reference stays aligned with the signal registry.
- `go/internal/cycleoutcome/cycleoutcome.go` — adds `PrebuildCause` and `PrebuildBrake` to `FailureInputs`, populates them in `FailureInputsFor`, and invokes the brake check and stamp/signal epilogue in `ApplyFailure`.
- `go/internal/cycleoutcome/prebuild_brake.go` — implements cause derivation, distinct-item window counting across inbox directories, `last_prebuild_cause` stamping through `inboxmover.UpdateItemJSON`, stale-cause clearing, and `INBOX_PREBUILD_BRAKE` emission.
- `go/internal/inboxbatch/fieldowner.go` — registers `LastPrebuildCauseField` (`last_prebuild_cause`) as a loop-owned stamp so item routing and intake treat it as a runtime stamp rather than authored text.
- `go/internal/policy/patch.go` — validates the pre-build brake keys inside `Policy.validate` so negative values fail `policy.Parse` loudly.
- `go/internal/policy/policy.go` — adds `prebuild_brake_items` and `prebuild_brake_window_cycles` fields to `Policy`.
- `go/internal/policy/prebuild_brake.go` — defines `PrebuildBrakeConfig`, `DefaultPrebuildBrakeConfig` (3 items, 15 cycles), `Policy.PrebuildBrakeConfig`, and non-negative validation.

## Design Decisions
Placing `prebuild_brake_items` and `prebuild_brake_window_cycles` directly on `Policy` matches the design specification without adding a custom `UnmarshalJSON` decoder. Evaluating the brake in `cycleoutcome.ApplyFailure` before `inboxmover.ApplyCycleOutcome` reuses `SystemLevel` release semantics so braked items skip quarantine and keep their continuations without duplicating `inboxmover/lifecycle` release logic.

## Verification
Unit tests in `policy`, `inboxbatch`, `cycleoutcome`, and `cmd/evolve` (`TestSignalsCodes`) pass with 100.0% statement coverage on all changed functions, and all four `go/acs/cycle2830` predicates pass.

## Compatibility
Existing policy files without `prebuild_brake_items` or `prebuild_brake_window_cycles` fall back to defaults (3 items, 15 cycles). Single-item repeated failures, distinct pre-build phase failures, failures outside the window, and post-build or host-fault failures keep their prior behavior.

## Limitations
The cause key currently carries the last failed pre-build phase name when `FailureInputsFor` runs without an upstream `SystemFailure.Category` signal.
