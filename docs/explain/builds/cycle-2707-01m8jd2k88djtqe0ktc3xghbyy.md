# Build Explanation — Cycle 2707

## Build Binding
- Cycle: 2707
- Base SHA: ade3651237b4410d3d4a277c3f109f62885a7e81

## Summary
`evolve wave suite` runs the console full test suite. While a wave runs, it gives at most 1 console full suite the slot and refuses a second request.

## Rationale
The rule of at most 1 console full suite was a memory note. Wave 185 reached a host load of 70 to 120 without it. A verb makes the rule a gate. The slot lives in `lanebudget`, which already owns the live wave pid file and the pid-liveness check.

## Changed Areas
- `go/internal/lanebudget/suiteslot.go` — adds `ClaimSuiteSlot`, `SuiteSlotPath` and `SuiteSlotFile`. A claim links a pid file with `os.Link`, so it is atomic. A dead holder is reclaimed.
- `go/internal/lanebudget/suiteslot_test.go` — tests the refusal, the reclaim, the release and the error path.
- `go/cmd/evolve/cmd_wave_suite.go` — adds the `wave suite` verb. It takes the slot only when a run lease is live. It refuses with exit 3. The text names the rule, the holder pid and the wave pid.
- `go/cmd/evolve/cmd_wave.go` — registers the `suite` sub-verb and its usage line. It adds the `waveEnv.suiteRun` runner field (default `sysexec.DefaultRunner`), so a test can replace the process runner of the suite.
- `go/cmd/evolve/cmd_wave_suite_test.go` — tests the `wave suite` verb with an injected `suiteRun`, so no test runs the real suite.
- `go/cmd/evolve/cmd_wave_test.go` — tests the refusal through the real sub-verb entry point.
- `go/acs/cycle2707/predicates_test.go` — the six cycle predicates, which run the built binary.
- `.evolve/evals/console-full-suite-guard-during-a-wave.md` — the eval of the task.
- `docs/operations/wave-operations.md` — states the rule for the console.
- `docs/architecture/packages/internal-lanebudget.md` — records the slot design and its tests.

## Design Decisions
The slot is a pid file, not a lock held by the process, so the refusal can name the holder. The slot is free when the holder pid is dead, so a killed holder never blocks the console. With no live wave, the verb takes no slot, as the acceptance requires.

## Verification
The ACS suite for cycle 2707 has red=0. The `lanebudget` and `cmd/evolve` wave tests pass.

## Compatibility
No existing verb changes. `wave suite` is a new sub-verb.

## Limitations
A reclaim race between two processes that both see a dead holder can remove a fresh slot. The window is a few instructions wide, and a claim retries 3 times.
