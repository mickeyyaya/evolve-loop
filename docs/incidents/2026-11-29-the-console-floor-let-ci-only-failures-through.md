---
schema: incident-record/1
id: 2026-11-29-the-console-floor-let-ci-only-failures-through
title: "The console floor let CI-only failures through: a zsh list, a moving base and apicover on new packages only"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [1899]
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

# The console floor let CI-only failures through: a zsh list, a moving base and apicover on new packages only

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-11-29 three defects in the console floor hid real failures or showed false ones. The floor is the set of CI-style checks that the console runs before a ship. A package list in one zsh variable did not split into words. The changed packages came from a diff against a moving `origin/main`, not the merge base. The apicover check ran only on new packages.

PR #1899 (MB3) went red in CI because a new exported signal code had no test that names it. The fix has two parts. The floor recipe is corrected in the console note `feedback_console_ship_runs_ci_floor`. A follow-up commit on #1899 names the code.

## Trigger and level

- **Trigger:** CI of PR #1899 failed in the per-package apicover step. The console tracker note of 09:50Z and 11:10Z names a "#1899 follow-up" in the gate chain and in the shipped list.
- **Impact:** one follow-up commit and one extra CI run on #1899. The false floor reds cost builder time during the swarm. No wrong code landed.
- **Level:** record. A gate of the console itself gave wrong answers in three ways.
- **Not verified:** the exact name of the unnamed signal code, the CI run id and the failed log of #1899. The tracker note does not keep them. The new code is not on `origin/main` yet.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| before 09:50 | #1899 (MB3, perf readings) ships. Its floor ran apicover for new packages only. | the console tracker note of the swarm round 1 |
| before 09:50 | CI of #1899 hard-fails in the apicover step: a new exported const in `signalcenter` has no test that names it. | the console note `feedback_console_ship_runs_ci_floor`, line "#1899" |
| 09:50 to 11:10 | The gate chain ships the follow-up commit of #1899, which names the code in a test. | the tracker note of 11:10Z |
| during the swarm | Floors read `F=1` on correct trees: the changed packages came from a diff against `origin/main`, which had moved. An `acs/cycleN` directory of newer main then failed with `[setup failed]` because it needs `-tags acs`. | the same console note, line "swarm" |
| during the swarm | `cover changed` reported "no profile" and `go test` got one bad path: the package list sat in one zsh variable. | the same console note, line "zsh" |

## Key logs

Source: the console note `feedback_console_ship_runs_ci_floor` (operator memory, not in the repository). The raw logs were not kept.

```text
go test: [setup failed]            # one variable held the whole package list under zsh
cover changed: no profile          # same cause
acs/cycleN [setup failed]          # a package of newer main, built without -tags acs
```

## Root cause and contributing factors

- **zsh word split:** zsh does not split an unquoted variable on spaces, so `$COVPKGS` reached `go test` as one argument that named no package. Bash splits it. The recipe was written for bash and ran in zsh.
- **Moving base:** `git diff --name-only origin/main` includes files that main gained after the branch point. The merge base (`git merge-base HEAD origin/main`) names only the change of the branch. During a wave, main moves, so each floor saw packages that the change did not touch.
- **Apicover on new packages only:** the CI step runs apicover for each package listed in `go/.apicover-enforce` (`go/Makefile:285-288`, `apicover-enforce`). A changed package on the list fails on any new unnamed export. `go/.apicover-enforce:586` lists `./internal/signalcenter`. A floor that ran apicover for new packages only did not see a new const in an old, enforced package.
- **Path trap:** the changed-package list must come from the repo root. From `go/` the pathspec `go` matches nothing.

## Analysis

The floor exists to run what CI runs that the commit gate does not. Each defect made the floor differ from CI in a way that nobody tested. One hid a failure (apicover). Two showed a failure that was not there (the zsh list and the moving base). The first one cost a CI round. The other two cost time and trust in the floor.

No gate checks the floor against the CI recipe. The class fix is a floor verb that derives the list itself. Then a person does not rebuild it for each ship.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Write each package as its own argument | Removes the zsh word split | Yes, as a rule of the console note |
| Derive the changed packages from `git merge-base HEAD origin/main`, run from the repo root | The list holds only the change of the branch | Yes |
| Run apicover for every changed package that `go/.apicover-enforce` lists | Matches the CI step; a new exported const needs a test that names it | Yes |
| Add the missing test to #1899 | Fixes that PR only | Yes, as the immediate fix |
| Build a verb that runs the whole floor with these derivations | Removes the manual recipe | No: not built; I found no item for it |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Follow-up commit on PR #1899 names the new signal code in a test.
- The console note `feedback_console_ship_runs_ci_floor` holds the three rules (own argument per package, merge-base diff, apicover for every changed enforced package).
- Open: a floor verb that derives the lists. No item exists for it at the time of writing.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when the next ships of the swarm pass the apicover step of CI without a follow-up commit.

## Lessons

- A floor that differs from the CI recipe is a gate with no owner. Derive each list from the same source that CI reads.
- Diff against the merge base, never against a branch that moves.
- A shell recipe that relies on word splitting is a bash recipe. Write each element as its own argument.
- Apicover applies to each changed package on the enforce list, not to new packages only.
