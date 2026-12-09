# Build Explanation — Cycle 2880

## Build Binding
- Cycle: 2880
- Base SHA: 571db694c0330704b055619e1f2de9f8ec97233b

## Summary
Two tests of `cmd/evolve` now assert the code of each loop halt signal. `cmd/evolve` is now in the apicover gate.

## Rationale
The two halt codes `CodeLoopHalt` and `CodeLoopZeroShipHalt` were named in no test. A test that compares only strings cannot see a change of the emitted code. Two existing tests already run the emitting paths, so each test now compares the event code to the constant. The rejected option is a new test file: it must repeat the setup of the existing tests.

## Changed Areas
- `go/cmd/evolve/cmd_loop_brake_halt_signal_test.go` — the brake test now requires that the loop.halt event has the code `CodeLoopHalt`.
- `go/cmd/evolve/cmd_loop_zeroship_window_test.go` — the halt reader now matches the event by `CodeLoopZeroShipHalt` and by the wire value.
- `go/.apicover-enforce` — adds `./cmd/evolve`, so the apicover gate covers it.

## Design Decisions
The wire value check stays a string, so a rename of the code value still fails a test. The constant check adds the proof that the emitting path uses the named code.

## Verification
`make apicover-check` for `./cmd/evolve` reports 12 exported, 12 covered, 0 uncovered. The four predicates of cycle 2880 pass, and each mutation of an emission site fails by assertion.

## Compatibility
No production code changes. The wire values of the codes stay the same.

## Limitations
Four tests of `cmd/evolve` fail in a sandbox that blocks writes under the home directory. They do not name a halt code.
