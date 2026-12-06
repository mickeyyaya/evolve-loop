# Build Explanation — Cycle 2823

## Build Binding
- Cycle: 2823
- Base SHA: 346347c377f3252044f8732732627e892871225a

## Summary
The gc plan now keeps the event channel segments that a subscription still has to read. The events policy loader and the channel categories were already in the tree, so this build adds only the retention hook (Protect).

## Rationale
Without the hook, gc deletes an expired segment while a subscription cursor still points into it. The hook reuses the existing tail-segment pin, so the plan code has one pin path and no new gc rule.

## Changed Areas
- `go/internal/gc/logprotect.go` — reads each subscription under `events/subs` and finds the lowest cursor for each channel. A group also counts its oldest PEL cursor.
- `go/internal/gc/logpin.go` — the tail-segment pin adds the segments that the subscriptions hold.
- `go/internal/gc/logcatalog.go` — the planner loads the holds once and passes them to each pin strategy.
- `go/internal/gc/logprotect_failsafe_test.go` — tests the fail-safe paths for a corrupt config, an unreadable cursor file and a missing cursor file.
- `go/cmd/evolve/cmd_gc_protect_test.go` — proves that the production gc plan reaches the hook.
- `go/acs/cycle2823/predicates_test.go` — the cycle predicates.
- `.evolve/evals/event-channels-e7-protect-cursor.md` — the eval for the task.

## Design Decisions
A segment is kept when its base is at or above the greatest base that does not exceed the cursor. A cursor below the oldest segment keeps every segment. A corrupt or unreadable file keeps the whole channel and adds a warning that names the file. A paused subscription holds nothing.

## Verification
The gc tests named in the cycle predicates pass, and the Protect code has 100% function coverage in `logprotect.go` and `logpin.go`.

## Compatibility
Plans without a subscription directory are unchanged and add no warning.

## Limitations
A subscription config that cannot be parsed keeps every channel, because its channels are unknown.
