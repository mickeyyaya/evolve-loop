---
schema: incident-record/1
id: 2026-11-29-the-cmd-evolve-darwin-timeout-hit-prs-1895-and-1897
title: "The cmd/evolve darwin 30-minute test timeout hit PRs 1895 and 1897 on their first runs"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: [1895, 1897]
items: [cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The cmd/evolve darwin 30-minute test timeout hit PRs 1895 and 1897 on their first runs

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-11-29 the darwin job of required CI failed on the first run of PR #1895 and of PR #1897. Both runs hit the 30-minute `go test` limit of the `cmd/evolve` package, at 1806 and 1810 seconds. A re-run turned each green. This is the same failure as the record [2026-11-26](2026-11-26-cmd-evolve-darwin-suite-at-the-30m-limit.md), so the cause is still not fixed.

## Trigger and level

- **Trigger:** the console tracker notes of 07:15Z and 07:30Z: "DARWIN TIMEOUT FLAKE hit #1895 and #1897 first runs (TestCLIContract_HarnessKillsEachMutantOfDossierShow, cmd/evolve 1806-1810s vs 30m)".
- **Impact:** one re-run of the darwin job for each PR. #1897 was bound after its re-run. No wrong code landed.
- **Level:** record. It is a repeat of a recorded failure, with two more reds in one day.
- **Not verified:** the CI run ids, which PR ran for which of the two durations, and the load of the runner. The tracker note gives the range only.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| before 05:55 | The first darwin run of #1895 fails at 30 minutes. | the tracker notes of 05:55Z and 07:15Z |
| before 07:15 | The first darwin run of #1897 fails at 30 minutes. A re-run is green. The linux CPU judge of #1897 is green on its own CI. | the tracker note of 07:15Z |
| 07:15 | The note names the owner item. The console takes it as part of the margin budget if no lane has it at boundary 194. | the tracker note of 07:15Z |

## Key logs

Source: the tracker note, which gives the test name and the duration range only.

```text
TestCLIContract_HarnessKillsEachMutantOfDossierShow   cmd/evolve  1806-1810s  vs 30m limit
```

The test is at `go/cmd/evolve/cli_contract_mutants_integration_test.go:100`. The 2026-11-26 record shows the same panic with each mutant subtest at about 1m39s.

## Root cause and contributing factors

- **Root cause:** the one test of `cmd/evolve` that runs one subtest per mutant takes about 1m39s for each subtest. The whole package run is close to the limit on the darwin runner. This is the cause of the 2026-11-26 record. This session found no new cause.
- **Contributing factor:** the 2026-11-26 record lists 4 reds from 2026-11-24 and 2026-11-26 (PRs 1789, 1790 and 1841, and one main run). This record adds 2 more. Six reds in six days show that the margin is small, not that one runner was slow.
- **Contributing factor:** the item has been open since 2026-11-25 (inbox file `.evolve/inbox/2026-11-25T00-59-45Z-cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout.json`). No cycle built it.
- **Not verified as a cause:** the console swarm load. CI runs on a GitHub runner, not on the console host, so I expect no link, but I did not check it.

## Analysis

A re-run hides the failure and costs one CI round each time. The count is now 6 reds of one test in 6 days (4 in the 2026-11-26 record, 2 here). The repeat shows that waiting for a lane to take the item does not fix a cause that reaches each PR. Raising the timeout moves the limit and hides growth, and the operator owns that value.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Re-run the failed darwin job | Green both times | Only as the immediate recovery |
| Raise the `go test` timeout | Hides growth; operator owns the value | No |
| Make the mutant harness cheaper (build once, run in parallel, or a separate job) | Removes the cause | Yes: item `cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout` |
| The console takes the item as part of the margin budget at boundary 194 | Stops waiting for a lane | Planned, not done |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Item `cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout`: add the evidence of 2026-11-29. The target of the item is unchanged: at least 10 minutes of margin for `cmd/evolve` on the macOS job.
- Item `ci-classify-names-a-test-timeout-and-a-rerun-red` (from the 2026-11-26 record) is still needed, so that a re-run green does not hide the recurrence.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- Open. No fix has landed.

## Lessons

- A recorded failure that repeats on each PR needs an owner now, not an unclaimed lane item.
- Count the reds of one test across records. The count, not the last red, sets the priority.
