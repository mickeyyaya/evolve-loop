---
schema: incident-record/1
id: 2026-11-29-console-swarm-workflows-launched-with-wrong-arguments
title: "Console swarm workflows launched with wrong arguments three times and with a padded worktree name once"
level: record
status: fixed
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

# Console swarm workflows launched with wrong arguments three times and with a padded worktree name once

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

Three times on 2026-11-29 a console swarm workflow launched with no real work. Twice it got placeholder arguments. Once (round 4) it got empty item arrays, and zero agents ran. Separately, the round-3 script padded the worktree names (`cl-swb-01`) while the console had created `cl-swb-1`. All 6 builders stopped with "W does not exist". They were right not to guess.

The console now builds the arguments with `jq` from the index files as `[{id, wt}]` with the explicit worktree path. The script throws on empty lists. The console checks that agents started right after launch.

## Trigger and level

- **Trigger:** a workflow that ended with no agents, and 6 builders that stopped with "W does not exist".
- **Impact:** three launches with no work and one round of 6 stopped builders. The lost time is not recorded. No wrong code landed.
- **Level:** record. It repeated three times in one day, so the launch step needed a fix at the source.
- **Not verified:** the workflow names, the times of the launches and the round numbers of the two placeholder launches. The stop text is known only as "W does not exist".

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| not recorded | A swarm workflow launches with placeholder arguments. No real work runs. | the facts given to the writer |
| not recorded | A second workflow launches with placeholder arguments. | the same |
| not recorded | Round 3: the script pads worktree names (`cl-swb-01`). The console created `cl-swb-1`. All 6 builders stop with "W does not exist". | the same |
| not recorded | Round 4: the workflow launches with empty item arrays. Zero agents run. | the same |
| not recorded | The console changes the launch: `jq` arguments, a throw on empty lists and a check that agents started. | the same |

The order of the two placeholder launches and the round 3 launch is not recorded.

## Key logs

No log was kept. The one message quoted by the facts is the stop message of the builders.

```text
round 3: script worktree name   cl-swb-01
round 3: console worktree name  cl-swb-1
builders (6 of 6): W does not exist     # stopped; did not guess a path
round 4: item arrays empty; agents run: 0
```

## Root cause and contributing factors

- **Hand-built arguments:** the console wrote the workflow arguments by hand. Placeholder values stayed in two launches. Empty arrays were passed in round 4.
- **No guard in the script:** the script accepted empty lists and ran with no agents. A workflow with no work looks like a success.
- **Name derived twice:** the script built the worktree name by padding the number. The console had built the worktree with the plain number. Two places held the same name rule, and they differed.
- **No check after launch:** nobody checked that agents had started. The empty round 4 run showed only in its completion notice. The name mismatch showed only when the round 3 results came back.

## Analysis

The cause is a launch step with no input check at either end. The console passed unchecked values. The script did not refuse empty input. A single source for the worktree path removes the name mismatch. The index files already hold the path that the console created. The script must read it and not rebuild it.

The builders behaved correctly. They stopped on a missing path and did not guess a path.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Build the arguments with `jq` from the index files as `[{id, wt}]` with the explicit worktree path | One source for the path; no placeholder; no padded name | Yes |
| The script throws on empty lists | An empty launch fails at once | Yes |
| The console checks that agents started right after launch | Finds a launch with no work in seconds | Yes |
| Pad or normalize the name in the script | Keeps two name rules | No |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The console builds the workflow arguments with `jq` from the index files.
- The script throws on empty item lists.
- The console checks after each launch that agents started.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when the next swarm launches show agents started at the first check, with no placeholder and no empty list.

## Lessons

- Never type workflow arguments by hand. Build them from the index files.
- A script must refuse empty input. A run with no work must not look like a success.
- Take the worktree path from the record of its creation. Do not rebuild a name.
- Check that agents started right after each launch.
