---
schema: incident-record/1
id: 2026-11-29-a-cycle-run-test-asserted-exact-stderr-around-a-host-reaper
title: "A cycle-run test asserted the exact stderr, but the production socket reaper of the test binary printed a line for a dead socket of the host"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A cycle-run test asserted the exact stderr, but the production socket reaper of the test binary printed a line for a dead socket of the host

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-11-29 the commit gate of the branch `cl/bb5-darwin-margin` failed in `go/cmd/evolve` on one test (`src-01`). The test `TestRunCycleRun_AnEnforceFleetLaneWithNoPoolRefusesAtStartupWithTheWholeTextAndShipsNothing` asserts the exact stderr of `evolve cycle run`. Before the refusal, `gcOrphanSessions` ran the socket reaper of the host, and it printed "orphan-socket GC (cycle-start): killed=1 dead per-run socket(s) skipped-live=4 errors=0". The test then passed when it ran alone (`src-02`).

The status is open. No fix exists. The fix idea is an action: the test injects a no-op socket reaper through `gccmd.InjectedReapers`.

## Trigger and level

- **Trigger:** the console gate queue printed `gate rc=1 real FAIL` for the branch `cl-bb5-darwin-margin` (`src-03`).
- **Impact:** one commit gate of the branch failed. The branch moves the dossier-show mutant harness out of `cmd/evolve` (commit `367bbd3da`). The next gate of the branch is not captured.
- **Level:** record. A test on main depends on the state of the host, and it stopped a console gate.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 19:58 | The gate queue starts the commit gate of `cl-bb5-darwin-margin` at a load of 8.67. | `src-03` |
| 20:08 | The queue starts the gate of `cl-swq-07`. The line before it gives `gate rc=1 real FAIL` and the name of the failed test, with no time. | `src-03` |
| 20:08:50 | The gate output is complete: `FAIL go/cmd/evolve 586.375s`, with one failed test at `cmd_loop_pool_id_test.go:319` (file time). | `src-01` |
| 20:22:30 | The test passes alone: `ok go/cmd/evolve 5.443s` (file time). The file name says three runs. The command line is not in the file, so the count of runs is not captured. | `src-02` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`, each as `<sha256>.<file>`. A "file time" is the modification time of the source at its source address, read with `stat` on 2026-11-30.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `bb5a-gate-fail.txt`, the output of the commit gate | `51ddfd06d5d958e275c27b4471cce2051e45562f17de20ee441569758ad508de` |
| `src-02` | `bb5a-alone-x3.txt`, the test alone | `5913a420cd051dccc790abbaa5f6926012a934548972c80a4079739b28cf66a8` |
| `src-03` | `pr1936-gate-queue-1.txt`, the gate queue | `5f298e11360d81c27bc925b101d2bdff91f1b2c3dc7212caead466c4652d931a` |

The failure (`src-01`, lines 1038 and 1039):

```text
--- FAIL: TestRunCycleRun_AnEnforceFleetLaneWithNoPoolRefusesAtStartupWithTheWholeTextAndShipsNothing (1.36s)
    cmd_loop_pool_id_test.go:319: rc=3 stderr="[loop] orphan-socket GC (cycle-start): killed=1 dead per-run socket(s) skipped-live=4 errors=0\nevolve cycle run: fleet.integration.stage=enforce needs a pool id (--pool), and this fleet lane has none; start the lane through evolve loop\n" stdout="", want exit 3, exactly "evolve cycle run: fleet.integration.stage=enforce needs a pool id (--pool), and this fleet lane has none; start the lane through evolve loop\n" and no output
```

The package results (`src-01`, lines 2620 to 2622) and the run alone (`src-02`):

```text
FAIL	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	586.375s
ok  	github.com/mickeyyaya/evolve-loop/go/internal/contractmutants	0.072s
ok  	github.com/mickeyyaya/evolve-loop/go/internal/repocontract	7.114s
ok  	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	5.443s
```

## Root cause and contributing factors

The code is at `0dfd8180b`. The cause is a hypothesis: the code read and the failure text agree, but no red-first test exists yet.

- **Root cause (hypothesis):** the test compares the whole stderr with one fixed line (`go/cmd/evolve/cmd_loop_pool_id_test.go:317-319`). But `runCycleRun` calls `wireCycleRun` (`go/cmd/evolve/cmd_cycle.go:257`), and that runs `gcOrphanSessions("cycle-start", stderr)` before the refusal (`cmd_cycle.go:367`). The refusal comes later from `shipIntegrationOf` (`go/cmd/evolve/cmd_cycle_integration.go:27`).
- **The host input:** `gcOrphanSessions` takes its reapers from `gccmd.ActiveReapers()` (`go/cmd/evolve/cmd_loop_control.go:225`). It prints the socket line only when the reaper killed a socket or had an error (`cmd_loop_control.go:232-235`). In the test binary of `cmd/evolve`, an `init` injects a no-op session reaper but the production socket reaper `swarm.ExecReapOrphanSockets` (`go/cmd/evolve/gc_reapers_fake_test.go:10-15`).
- **Where the reaper looks:** `bridge.TmuxSocketDir()` reads `TMUX_TMPDIR`, or else `/tmp` (`go/internal/bridge/tmux.go:90-96`). `tmuxtest.Main` sets only the socket name (`go/internal/tmuxtest/tmuxtest.go:65-82`). So the reaper of the test lists the socket folder of the host user, unless the caller sets `TMUX_TMPDIR`.
- **Why it passed alone:** the line shows only when a socket with a dead owner exists at that moment. Which socket the run killed is not captured.
- **Contributing factor, host side effect:** the socket name pattern matches the `t` sockets of tests and the `p` sockets of real runs (`go/internal/swarm/reap_orphans.go:111`). The reaper kills the tmux server of each socket whose owner process is dead (`reap_orphans.go:123-148`). So a test run can kill a dead-owner server of another process on the host.

## Analysis

- **Symptom:** the stderr of the test had one more line before the expected refusal (`src-01`).
- **Chain:** 1. the test fails ← 2. the stderr has the socket GC line first ← 3. `gcOrphanSessions` printed it, because the reaper killed 1 dead socket ← 4. the test binary injects the production socket reaper ← 5. the reaper reads the socket folder of the host.
- **Escape:** CI runners and a run alone have no dead `evolve-bridge` socket, so the test passes there. On the console host, many runs leave sockets, so the result depends on the time of the run. No guard refuses a test that reads the host socket folder.
- **Instance fix:** none yet.
- **Class fix (open):** the test binary of `cmd/evolve` also injects a no-op socket reaper. Or each test that asserts the stderr of a cycle start injects one.
- **Regression test (planned):** inject a socket reaper that reports `killed=1`. The test is then red with the current code, and green when the test injects its own no-op reaper.

## Approaches taken

1. **Run the test alone** (`src-02`). It passed. This shows that the test does not fail by itself, and it fixes nothing.
2. **Inject a no-op socket reaper in the test through `gccmd.InjectedReapers`.** Not done. It is the first action.
3. **Assert only the refusal line, not the whole stderr.** Rejected for now: the test asserts "the whole text" by design, and the reaper is the host input to remove.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Inject a no-op `Sockets` reaper through `gccmd.InjectedReapers` for this test, and prove it red-first with a reaper that reports `killed=1`.
- The test binary of `go/cmd/evolve` must not reach the host socket folder at all. `tmuxtest.Main` selects a test socket name (`go/internal/tmuxtest/tmuxtest.go:65-74`), but `bridge.TmuxSocketDir()` stays the host folder (`go/internal/bridge/tmux.go:90-96`). `gc_reapers_fake_test.go:13` and `cmd_loop_m4_test.go:79,113` inject `swarm.ExecReapOrphanSockets`. The console files this as the inbox item `cmd-evolve-tests-never-reap-host-tmux-sockets`.
- Decide if the `init` of `gc_reapers_fake_test.go` keeps the production socket reaper for the whole test binary. Each test that needs the real reaper can inject it.
- Make the test binary of `cmd/evolve` set `TMUX_TMPDIR` to a test folder, so that no test reaper reads the socket folder of the host user.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the count of console gates that fail on this test. The target is 0 over the next 20 console gates after the fix lands.

## Lessons

- A test that asserts the whole stderr must replace each step that writes to stderr from host state. Here the socket reaper was the step that the test did not replace.
- A test reaper that reads the socket folder of the host user can act on other processes. The action on `TMUX_TMPDIR` removes that reach.
