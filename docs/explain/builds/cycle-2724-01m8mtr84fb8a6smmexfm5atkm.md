# Build Explanation — Cycle 2724

## Build Binding
- Cycle: 2724
- Base SHA: 0952775e099c4ae475cfa603a7a3a4d4f6b7deb9

## Summary
The build floor now decides before each retake of a red test run. It gives no retake when two runs at one tree gave the same failure lines. It gives no retake when the retakes of the cycle reach a budget from `policy.json`. It gives no retake while the host load for each core is over a threshold from `policy.json`. Each skip emits one signal that names its class.

## Rationale
In cycle 2707 the floor ran 14 times, and each red got a retake with no memory. A host-state failure came back with the same lines each time, and each retake added load to a host that was already slow. One decision point in `retakeFloorOutcome` covers the unit, tagged and cover floors. The alternatives (a budget only, a load gate only, no retake) each leave one of the three cases open. The scored comparison is in the design note.

## Changed Areas
- `go/internal/core/build_floor_retake_controller.go` — new. It holds the ledger of retakes and settled failures, the tree fingerprint, the failure signature, the three stop rules and the skip signal.
- `go/internal/core/build_floor_retake.go` — `retakeFloorOutcome` plans the retake under the lock and returns the new `floorRetakeSkipped` outcome when the controller stops it. A red retake signal now carries `class`. `coverRetakeResult` keeps the first red of the cover floor when the retake was skipped.
- `go/internal/policy/routing_gates.go` — two new gate keys, `floor_retake_budget` (an explicit 0 is kept) and `floor_retake_load_per_core`, with compiled defaults of 3 and 1.5.
- `go/internal/hostpressure/system.go` — `SystemReader` and `SystemRun` move the real host reader into the package that owns the reading. The floor and the fleet sampler share it.
- `go/cmd/evolve/cmd_loop_hostpressure.go` — the fleet sampler uses `hostpressure.SystemReader`, and its private copy of the reader is removed.
- `docs/architecture/signal-codes.md` — regenerated from the code registry for `BUILD_FLOOR_RETAKE_SKIPPED`.
- `docs/architecture/packages/internal-core.md` — describes the controller and its invariants.
- `docs/architecture/packages/internal-hostpressure.md` — describes `SystemReader` and `SystemRun`.
- `docs/research/build-floor-retry-controller-2026-11.md` — the design note with four scored approaches and the trace of the 14 floor runs.
- `docs/research-index/2026-11-30-03-build-floor-retry-controller.md` — the index entry of the design note.
- `go/internal/core/testdata/gitstarts.json` — the git-start ceiling of the core tests rises from 730 to 736. The new controller tests use git fixtures.
- `.evolve/evals/build-floor-retry-classifies-host-state-failures.md` — the eval of the task, with its score caps.

## Design Decisions
The controller decides while it holds the integration-tier lock. The ledger, the budget and the load reading are then current. The ledger lives in the memory of the process, keyed by project root, cycle and package label. A tree is identified by a hash of the tracked diff and the untracked files without `.evolve/`. A tree that cannot be hashed counts as unknown, and then no retake is ever called deterministic.

## Verification
The `TestFloorRetake_*` tests run through the real floor entry points. They cover the repeated failure and the budget in the unit and cover floors. They cover the load skip with its reading and threshold. They also replay the 14 floor runs of cycle 2707. The policy tests cover the defaults and the explicit zero. Each function of the controller file is at 100% coverage under those tests.

## Compatibility
A floor that meets a one-off red still gets one retake while the budget lasts and the host is quiet. The signal codes `BUILD_FLOOR_RETAKE_GREEN` and `BUILD_FLOOR_RETAKE_RED` keep their meaning. The new keys have defaults, so an existing `policy.json` needs no change.

## Limitations
The ledger does not survive a restart of the process. The load reading is the one-minute load average. A test that is flaky in the same way twice at one tree is a RED.
