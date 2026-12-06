# Build Explanation — Cycle 2822

## Build Binding
- Cycle: 2822
- Base SHA: 9933104e2e04015d47bdef3d44993a28ab7dd43d

## Summary
The composed-tree gates now record `go version` once when the cycle builds its composed-gate runner and compare it before each gate. A changed toolchain refuses every gate as class ENV with both versions. The version is written into the gate log header and the shadow record. The policy key `gates.toolchain_pin` sets GOTOOLCHAIN to the recorded version.

## Rationale
Wave 198 moved the host Go from 1.27.2 to 1.27.4 mid-wave, and no gate log named the Go that ran it. A recorded version plus a per-gate comparison turns a silent change into a typed ENV refusal. ENV is an infra class, so a refusal never counts as a red.

## Changed Areas
- `go/internal/core/toolchain_pin.go` — new `ToolchainPin`, its admission, the two typed errors, `ToolchainRefusal` and `GoVersionReader`.
- `go/internal/ciparity/composedgates.go` — new cause `CauseEnv` for a refusal of the environment.
- `go/internal/core/composition_carryforward.go` — `composedRedClass` treats `CauseEnv` as infra, like a timeout.
- `go/internal/policy/routing_gates.go` — new key `gates.toolchain_pin`, default off.
- `go/internal/scopedset/record.go` — the shadow record carries the `toolchain` field.
- `go/cmd/evolve/cmd_composition_wiring.go` — the runner records the pin at construction, admits each gate run, and sets GOTOOLCHAIN under the policy.
- `go/cmd/evolve/cmd_composition_gatelog.go` — the gate log header gets a `toolchain=` line after the GOMAXPROCS line.
- `go/cmd/evolve/cmd_composition_shadow.go` — `recordScopedShadow` takes the toolchain and stores it in the record.

## Design Decisions
The pin lives in `core`. It receives its reader as a function. Tests inject a fake host and never change a real toolchain. The policy key is data, not a flag. The runner reads it for each gate from the site project. A nil pin keeps every older constructor unchanged.

## Verification
The tests of `toolchain_pin_test.go`, `cmd_composition_toolchain_test.go` and `gates_toolchainpin_test.go` cover refusal, the unchanged path, the log header, the shadow record, the pin policy and the missing toolchain. The four ACS predicates of cycle 2822 run the same tests.

## Compatibility
With the key absent the behavior is as before, plus one `toolchain=` log line and one record field. `composedGatesShadowed`, `composedGatesWith` and `composedGatesTokened` run without a pin.

## Limitations
A wave that cannot read `go version` at start logs it and runs the gates unpinned. The pin covers the composed-tree gates only. The record read (`go/cmd/evolve/cmd_composition_wiring.go:115`) runs in the current directory, and the admission read (`go/cmd/evolve/cmd_composition_wiring.go:164`) runs in `<worktree>/go`, so the two reads can use different directories.
