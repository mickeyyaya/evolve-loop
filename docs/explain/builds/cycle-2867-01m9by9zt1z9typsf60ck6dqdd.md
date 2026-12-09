# Build Explanation — Cycle 2867

## Build Binding
- Cycle: 2867
- Base SHA: cd0df8fa6ab35ab34b4862d70d4884515e9f7332

## Summary
The new verb `evolve cycle park` ends one live lane cycle at a planned boundary with the PARKED outcome. It keeps the worktree, the commits and the item. It frees the lane slot at once, and a later resume continues from the saved phase.

## Rationale
An operator had two options: stop the whole wave, or seal one cycle with a reset. A reset loses the lane. The verb reuses the resume grant, the inbox claim release and the run lease, so no new resume path exists. This build continues cycle 2839, whose only failure was a parallel-default test. The cause was a process-global signal sender. This build injects the sender and the clock, so each park test runs in parallel.

## Changed Areas
- `go/cmd/evolve/cmd_cycle_park.go` — the verb. `cycleParkDeps` carries the signal sender and the clock, and `defaultCycleParkDeps` builds them from the process host. The verb refuses a lane in the ship phase or at the ship window. Then it saves the resume point and writes the park record. Last, it releases the claims and the lease, and signals the owner.
- `go/cmd/evolve/cmd_cycle.go` — routes the `park` subcommand and names it in the usage line.
- `go/cmd/evolve/cmd_fleet.go` — `parkedLaneExit` maps a signalled lane that parked to the deferred exit, so the pool does not count it as failed.
- `go/cmd/evolve/cmd_inbox_signals_test.go` — pins the new inbox-claim release site in the pin list.
- `go/cmd/evolve/cmd_root_guard_test.go` — pins `keepParkedWork` as a root that subscribes the publisher.
- `go/internal/cyclestate/park.go` — the PARKED outcome and the park record with its atomic write. The lookup of a parked owner pid honours only a record younger than ten minutes. A new function clears a record.
- `go/internal/checkpoint/autoresume.go` — `ParkCheckpoint` re-enables the resume grant at the live phase and keeps the base commit and the scope.
- `go/internal/runlease/runlease.go` — `Release` removes the lease so the pool counts the slot free at once.
- `go/internal/shipwindow/shipwindow.go` — `HeldBy` tells if a live pid owns the ship window.

## Design Decisions
The signal sender and the clock are injected values, not a package variable. This follows the rule that a test cannot kill a real process. The refusal order is ship phase, then ship window. The release order is checkpoint, park record, claims, lease, signal. A failure of the claim release, the lease release or the signal clears the park record. A later real failure of the lane is then never reported as deferred.

## Verification
The cmd tests in `cmd_cycle_park_test.go` cover the four acceptance criteria. Each new export has a unit test in its package. The ACS predicates of cycle 2867 drive the built binary, and `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` passes with no serial entry.

## Compatibility
No flag or setting is added. Existing verbs and the resume path are unchanged.

## Limitations
The lane process ends on SIGTERM without a graceful phase wrap-up. The parked work is what the worktree holds at that moment. The sequential loop does not map a parked exit.
