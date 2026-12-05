---
schema: incident-record/1
id: 2026-12-04-the-composed-recheck-ran-at-one-cpu-and-timed-out-at-20-minutes
title: "The composed re-check ran at one CPU and timed out at 20 minutes in cycle 2776"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
commits: []
items: [10x-h-recheck-share]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The composed re-check ran at one CPU and timed out at 20 minutes in cycle 2776

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

The composed re-check of cycle 2776 ran the `test` gate with `-race` and one CPU. The package `cmd/evolve` did not finish in 20 minutes, and the Go test binary stopped with "panic: test timed out after 20m0s". The log has 0 `--- FAIL` lines and 0 races. So the red was a timeout, not a failed test.

The re-check took the lane share of the CPUs. At width 10 the lane share is 1. The boundary batch runs the same make tiers with the batch share, which is 6 at 14 CPUs. The re-check did not call the resolver of the batch share.

## Trigger and level

- **Trigger:** the composed `test` gate of cycle 2776 failed with `FAIL cmd/evolve 1201.189s`.
- **Impact:** the re-check gave a red for a change that had no failed test. The carry-forward fell back to a full re-audit.
- **Level:** record. The error reached a gate, and the fix changes code.

## Timeline

| Time | Event | Evidence |
|---|---|---|
| wave 197 | A composed re-check of `cmd/evolve` passed at 2 CPUs. The mean time of such a re-check was 1,426 s. | plan `host-verification-lock-at-10-lanes-2026-12.md`, finding F28 and the reading 05 of `wave197-10x-notes.md` |
| wave 198, cycle 2776 | The re-check ran at width 10 with 1 CPU and timed out at 1,201.189 s. | `runtime/.evolve/runs/cycle-2776/composed-gate-test.log`, lines 2628-2630 and 5491 |

## Key logs

```text
panic: test timed out after 20m0s
FAIL	cmd/evolve	1201.189s
```

Source: `runtime/.evolve/runs/cycle-2776/composed-gate-test.log`, lines 2628-2630 and 5491, trimmed. The log has 0 `--- FAIL` lines and 0 races. One subtest ran at the alarm.

## Root cause and contributing factors

- **Root cause, the wrong share (verified from the code):** `composedGateRun.gate` set `GOMAXPROCS` with `lanebudget.Env`. That function gives the lane share, which is 1 at width 10 (`go/cmd/evolve/cmd_composition_wiring.go`, before the fix). The batch share has one resolver: `(*consoleTokens).procs` in `go/cmd/evolve/cmd_integration_procs.go`.
- **Contributing factor, no `-p` flag:** `make test` runs `go test -race -count=1 -cover -timeout 20m` with no `-p` (`go/Makefile`). So `go test` takes `-p` and `-parallel` from `GOMAXPROCS`. At 1 CPU it runs one package and one test at a time.
- **Contributing factor, a large package set:** a change to `cmd/evolve` puts that package in the scope of the `test` gate (`FAST_PKGS`). The count of tests in `cmd/evolve` is the cause of its run time, not one file.
- **Contributing factor, no record of the share:** the gate log did not show `GOMAXPROCS` or the CPU time of the run. A reader saw no sign that the run had 1 CPU.

## Analysis

- A run at 2 CPUs passed in wave 197 with a mean of 1,426 s. A run at 1 CPU needs more time than the 20-minute limit of the package.
- The boundary batch runs the same make tiers on a composed tree at the boundary. It does not run beside a re-check, which runs in the wave inside the ship window.
- Two other users take the batch share from the same resolver: the loop batch gate (`cmd_loop_driver.go:170`) and the console wave suite (`cmd_wave_suite.go:35`). This fix does not change them.

## Approaches taken

1. Raise the 20-minute limit. Rejected: it hides the cause and slows each red.
2. Compute the share again inside the re-check. Rejected: it makes a second home for one belief.
3. Call the one resolver of the batch share. Chosen.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The composed re-check calls `(*consoleTokens).procs` for its share (`composedGatesTokened` in `go/cmd/evolve/cmd_composition_wiring.go`).
- The composed gate log records `GOMAXPROCS=<n>` as its first line and `cpu=<duration>` as its last line.
- Tests: `TestComposedGate_AtWidthTenOnFourteenCPUsTakesTheBatchShareOfSix` and `TestComposedGate_TheGateLogRecordsGOMAXPROCSAndTheCPUOfTheRun`.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The pass test is in wave 199. It needs 0 composed `test` gate timeouts at 1,199 s or more. It needs `GOMAXPROCS=6` in the gate log at width 10.
- The median `recheck_ms` of re-checks that include `./cmd/evolve` must be 1,000 s or less.

## Open follow-up

- Show in wave 199 if the loop batch gate and the console wave suite run beside a re-check.

## Lessons

- One belief has one home. A second gate that needs the batch share calls its resolver.
- A gate log must show the CPU budget of its run. A timeout without that fact looks like a failed test.
