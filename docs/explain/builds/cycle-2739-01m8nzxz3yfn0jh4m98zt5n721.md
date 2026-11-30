# Build Explanation — Cycle 2739

## Build Binding
- Cycle: 2739
- Base SHA: 7b8f4384f065b29705fbe77360fee1d64b0d98dd

## Summary
`evolve signals tail --follow` is now a view over the `signals` event channel, and the phase watchdog waits on kernel write notices with one deadline. `evolve wave watch` prints the lines of the `loop` and `cycle` channels, and `evolve bridge watch --follow` wakes on its feed. None of them arms a poll timer, except the 5 s fallback read of the wave watch.

## Rationale
The two readers polled with a one-second timer and a 15-second sleep. The event channels already give a kernel wake through the `wake` package. Reuse of the existing event reader and wake waiter avoids a second wait design. A follow with a cycle reads the channel from its start and ends at the seal of that cycle. A follow with no cycle reads only new records, so a new arm replays nothing. The reader tracks cursors, so a record prints once.

## Changed Areas
- `go/cmd/evolve/cmd_signals_tail_follow.go` — new follow path. It opens the event reader through an injectable opener, prints signals, names gaps on stderr, and ends at the seal or on cancel.
- `go/cmd/evolve/cmd_signals_tail.go` — one pass over the per-cycle streams for the non-follow modes. The lane polling, the poll timer and the follow state are removed. The methods have unique names.
- `go/cmd/evolve/cmd_signals_tail_channel.go` — the channel print is one read. The follow of a channel moved to the new follow path.
- `go/cmd/evolve/cmd_signals.go` — the command no longer passes a poll interval.
- `go/cmd/evolve/cmd_signals_tail_test.go` — the tests of the removed lane follow are deleted, and the channel follow test no longer sets a poll interval.
- `go/cmd/evolve/cmd_signals_tail_backfill_e3_test.go` — the tests of the removed lane internals are deleted, and the tests of the newest stream carry the `SignalsTail` name.
- `go/cmd/evolve/cmd_signals_tail_e12_test.go` — the E12 follow tests.
- `go/cmd/evolve/cmd_signals_tail_wave_e12_test.go` — tests of the live wave, the follow write failure and the kernel opener faults.
- `go/internal/phasewatchdog/phasewatchdog.go` — the loop arms a watch, waits for a write or for one deadline, and uses the same waiter for the grace. `Sleep`, `PollS` and `StopAfter` are removed.
- `go/internal/phasewatchdog/phasewatchdog_test.go` — the tests of the sleep loop are deleted.
- `go/internal/phasewatchdog/phasewatchdog_wake_test.go` — the E12 watchdog tests.
- `go/internal/phasewatchdog/phasewatchdog_waiter_test.go` — tests of the stall evidence, the fresh files, the phase advance, the waiter faults and the arm targets.
- `go/internal/cli/phasecmd/phase_watchdog.go` — the config no longer carries a poll interval.
- `go/internal/cli/phasecmd/phase_watchdog_test.go` — the config tests no longer read a poll interval.
- `go/cmd/evolve/testdata/testaudit-baseline.json` — the stale row of a deleted test is removed.
- `go/internal/phasewatchdog/testdata/testaudit-baseline.json` — the stale row of a deleted test is removed.
- `docs/architecture/packages/internal-phasewatchdog.md` — the design page describes the wake loop.
- `go/acs/cycle2739/predicates_test.go` and `go/acs/cycle2739/live_watch_test.go` — 12 of the 15 predicates of this build. Nine run the named E12 tests and measure function coverage. Three drive the real binary through `events watch --channel loop,cycle`. The other three are in `go/acs/cycle2739/bridge_follow_kernel_test.go`.
- `go/cmd/evolve/cmd_wave_watch_events.go` — the wave watch loop reads the items of the `loop` and `cycle` channels. A `phase.dispatched` record prints a phase line. A `ship.landed` record prints a shipped line.
- `go/cmd/evolve/cmd_wave_watch_events.go` (continued) — a pool `loop.wave` record prints a pool line. A `loop.exit` record of the pid of the wave ends the watch with 0. A live `loop.lost` record of that pid ends it with exit 21. A historical loss, or a loss of another pid, ends nothing.
- `go/cmd/evolve/cmd_wave_status.go` — `runWaveWatch` calls the new loop. The pool lines of the channel and of `.evolve/signals.ndjson` share one id set, so a record prints once. The phase and ship lines of the channel and of the state files share one last-line map.
- `go/internal/wave/events.go` and `go/internal/wave/events_test.go` — the new event kind `loop-lost` and its text.
- `go/cmd/evolve/cmd_bridge_watch.go` and `go/cmd/evolve/cmd_bridge_watch_test.go` — `--follow` arms the kernel waiter on the workspace and on the feed file. A directory watch does not wake on an append on darwin. It arms the feed file again when the feed appears later, and reads the feed after each wake. The ticker and `watchFollowInterval` are removed. The tests use a fake waiter.
- `go/cmd/evolve/parallel_serial_tests_test.go` — the list of serial tests loses the four tests of the removed seam.
- `go/cmd/evolve/cmd_signals_tail_follow.go` — a wave follow with no `--cycle` ends when every lane that held a live lease at its start has sealed.
- `go/internal/policy/dispatch.go` and `go/internal/policy/observer_config_param_test.go` — the observer policy loses `watchdog_poll_s`. A policy file that names it still loads.
- `go/internal/cli/phasecmd/phases_misc_backfill_f2_test.go` — the help text pin no longer names the key.
- `docs/architecture/event-channels.md` and `docs/reference/evolve-commands.md` — the exit code 21, the wave follow end and the retired key.
- `go/cmd/evolve/cmd_bridge_watch_rearm_test.go` and `go/acs/cycle2739/bridge_follow_kernel_test.go` — these tests cover the feed-file arm, the second arm when the feed appears, and the real kernel wake on an append.
- `go/cmd/evolve/cmd_wave_watch_consume_test.go`, `go/cmd/evolve/cmd_wave_watch_e12_test.go`, `go/cmd/evolve/cmd_bridge_watch_e12_test.go`, `go/cmd/evolve/cmd_signals_tail_lane_e12_test.go`, `go/cmd/evolve/cmd_root_cycle_record_e12_test.go`, `go/internal/policy/observer_watchdog_poll_retired_test.go` and `go/internal/cli/phasecmd/phase_watchdog_help_e12_test.go` — the tests of the wave watch, the bridge follow, the wave follow end and the retired key.
- `.evolve/evals/e12-wave-watch-channel-lines.md`, `.evolve/evals/e12-bridge-watch-feed-wake.md`, `.evolve/evals/e12-wave-follow-lane-end-and-poll-key.md` and `.evolve/evals/event-notification-protocol-e12-poller-migrations.md` — the graders of this round.
- `.evolve/evals/e12-signals-tail-channel-view.md` — the graders of the signals tail view.
- `.evolve/evals/e12-phasewatchdog-wake-on-writes.md` — the graders of the watchdog wake.
- `docs/private/research/archived-2026-11-30/superseded-predicate-packages/cycle2717/predicates_test.go` — the predicate package of cycle 2717 moves to the archive, because the cycle 2739 predicates replace it.
- `docs/private/research/archived-2026-11-30/unshipped-build-explanations/cycle-2717-01m8k6dqtrdk0a91he50chsmdp.md` — the explanation of the unshipped cycle 2717 moves to the archive.
- `go/cmd/evolve/cmd_disk_floor_one_home_test.go` — the one-home test lists the new follow file.
- `go/cmd/evolve/cmd_e12_correction2_test.go` — tests of the corrections of the second E12 round.
- `go/internal/phasewatchdog/phasewatchdog_test.go` — the tests of the sleep loop are deleted.

## Design Decisions
The watchdog takes a `Waiter` with `Arm` and `Wait`, the same shape as the event reader port, so a fake drives every path. The wait deadline is the earlier of the warning time and the stall time of the current baseline. A write moves it later, and a grace wait never moves. The follow opener reuses the `eventsWatchEnv` seams, so the policy, the route and the waiter have one home.

## Verification
The 15 predicates of cycle 2739 pass. `go test -count=1` passes for `internal/phasewatchdog` and `internal/cli/phasecmd`. Every function of the signals tail files and of the watchdog, except the best-effort event writer, has 100% coverage.

## Compatibility
The non-follow modes of `signals tail` print as before. A wave follow ends when every lane with a live lease at its start has sealed, as before. A seal of a cycle with no lease ends nothing.

The `watchdog_poll_s` policy key is retired. An old policy file that names it still loads, and the key does nothing. The `wave watch` exit 21 is new. It happens only when the channel carries the loss.

## Limitations
The no-poll guard test is a protected path, so the console adds the new files to it. The E14 moves (loop-stop wait, detach boot wait, dashboard, bridge supervisor and phase observer pollers) are deferred. The wave watch keeps a 5 s deadline for the state that no channel carries. The per-cycle stream file `.evolve/signals.ndjson` is not retired in this build.
