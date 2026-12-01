---
schema: incident-record/1
id: 2026-12-01-the-commit-gate-refused-units-whose-base-lacked-a-newer-package
title: "The commit gate refused units whose base lacked a package that landed after they started"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: [commit-gate-pack-drift-after-local-landing]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The commit gate refused units whose base lacked a package that landed after they started

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-12-01 the commit gate refused two console units with one fingerprint. The repo-contract scanner pack was red on packages that the unit tree did not have: `[setup failed]`, "directory not found". S3a (base `378204b3ec`) was red on `./internal/poolrotation` and `./internal/treeidentity`. T1b (base `198cdf1545`) was red on `./internal/mainsource`. Each package landed on local main after the unit started.

The cause: the list of the scanner pack is Go data in the runtime binary, and the console rebuilds that binary after each local landing. The gate then tests the packages of the newer main in the older unit tree. The remedy in the run was to rebuild each unit on the current main and run its attesting seats again. The class fix is the open item `commit-gate-pack-drift-after-local-landing`.

## Trigger and level

- **Trigger:** the gate of S3a at 15:11Z and the second gate of T1b at 21:14Z each exited 1 with `repo-contract scanner pack RED`.
- **Impact:** each unit needed a rebuild on the new main and a new round of seats. The S3a rebuild also brought a silent wrong merge in a spec (see the [record of the three-way apply](2026-12-01-a-three-way-apply-merged-a-package-spec-wrong-with-no-conflict-marker.md)).
- **Level:** record. Two units show one fingerprint, and each local landing can repeat it.

## Timeline

The times are UTC on 2026-12-01; at +08:00 the last events fall on 2026-12-02. `fix.launched`, `decisions.tsv`, `items-pending/` and `bootstrap/` are in `scratchpad/console-queue/`, the work folder of the console. The home path is shortened to `~`.

| Time | Event | Evidence |
|---|---|---|
| 07:14 | Local main moves to `378204b3ec` (S1 and S1b). | `fix.launched`, row of 07:14:02Z |
| 09:35 | The S3a build starts from `378204b3ec`. | `fix.launched`, row of 09:35:37Z |
| 12:36 | Batch 7 lands 13 units, and local main is `c9914bd2ee`. T5a adds `internal/poolrotation`, and T2a adds `internal/treeidentity`. The console rebuilds the runtime binary. | `decisions.tsv`, row of 12:36:13Z; `git log --diff-filter=A` gives `3f802759f9` and `c39ca2dd06` |
| 15:07 | Batch 9 lands T1a, and local main is `198cdf1545`. The runtime binary is `198cdf154505`. | `decisions.tsv`, row of 15:07:28Z |
| 15:11 | The gate of S3a exits 1: the pack is red on `poolrotation` and `treeidentity`. | `~/ai/claude/evolve-loop/dev/cl-local-first-s3a/.evolve/evidence/gate2.txt`, lines 2 to 8 |
| 15:11 | The console rebuilds S3a on `198cdf1545` with `git apply --3way`, as `dev/cl-local-first-s3a-m1`. | `fix.launched`, row of 15:12:15Z; `bootstrap/s3a.apply.txt` |
| 15:32 | The T1b build starts from `198cdf1545`. | `fix.launched`, row of 15:32:35Z |
| 15:33 | The gate of the rebuilt S3a passes. | `decisions.tsv`, row of 15:33:16Z |
| 16:04 | Batch 10 lands S3a, and local main is `7bee2c019d`. S3a adds `internal/mainsource`. The runtime binary is `7bee2c019db3`. | `decisions.tsv`, row of 16:04:27Z |
| 21:14 | The second gate of T1b exits 1: the pack is red on `mainsource`. | `~/ai/claude/evolve-loop/dev/cl-10x-t1b-wave-suite-cap/.evolve/evidence/gate.txt`, lines 2 to 6 |
| 21:15 | The console rebuilds T1b on `7bee2c019d` as `dev/cl-10x-t1b-wave-suite-cap-m1`. Each file applies cleanly. | `bootstrap/t1b.apply.txt`; `git log -1` of the rebuild |
| 21:16 | The console writes the item `commit-gate-pack-drift-after-local-landing`. | the file time of `items-pending/commit-gate-pack-drift-after-local-landing.json` |
| 21:17 to 21:19 | The simplifier seat and the code-review seat run again on the rebuilt T1b. | the file times of `seat-simp.json` and `seat-cr.json` in its `.evolve/evidence/` |

The first copy of the item named `gate1.txt`, line 2, as the evidence of S3a. That file is not kept: the S3a worktree holds only `gate2.txt`, and its line 2 has the refusal. The item in the inbox cites `gate2.txt`.

## Key logs

```text
[commit-gate] go: repo-contract scanner pack RED: ./internal/poolrotation [build failed], ./internal/treeidentity [build failed] — the commit gate refuses a commit while one is red. ...
# ./internal/poolrotation
stat ~/ai/claude/evolve-loop/dev/cl-local-first-s3a/go/internal/poolrotation: directory not found
FAIL	./internal/poolrotation [setup failed]
# ./internal/treeidentity
stat ~/ai/claude/evolve-loop/dev/cl-local-first-s3a/go/internal/treeidentity: directory not found
FAIL	./internal/treeidentity [setup failed]
```

Source: S3a `gate2.txt`, lines 2 to 8, with the home path shortened and the end of line 2 cut.

```text
[commit-gate] go: repo-contract scanner pack RED: ./internal/mainsource [build failed] — the commit gate refuses a commit while one is red. ...
# ./internal/mainsource
stat ~/ai/claude/evolve-loop/dev/cl-10x-t1b-wave-suite-cap/go/internal/mainsource: directory not found
FAIL	./internal/mainsource [setup failed]
```

Source: T1b `gate.txt`, lines 2 to 6 of 6, with the home path shortened and the end of line 2 cut.

## Root cause and contributing factors

- **Root cause, the pack list comes from the binary (verified):** `treeReadingSelections` is a Go variable (`go/internal/repocontract/repocontract.go:55`). On main `7bee2c019d` it lists `./internal/mainsource` (line 232), `./internal/poolrotation` (line 251) and `./internal/treeidentity` (line 277).
- **The run (verified):** the gate runs each listed package in the unit tree. The gate text shows the path of the unit tree, and `repocontract.PackRuns` takes `in.Worktree` (`go/internal/core/repo_contract_floor.go:62`). A package that the tree lacks fails with "directory not found" and `[setup failed]`.
- **The binary moves (verified):** after each local landing the console rebuilds the runtime binary from the new main. The decision rows of 12:36:13Z, 14:04:27Z, 15:07:28Z and 16:04:27Z each name the new binary.
- **Contributing factor, many landings:** local main moved at least six times on 2026-12-01, in batch 3 and in batches 6 to 10. Each move that adds a scanner package makes each unit on an older base fail.
- **Contributing factor, a late refusal:** the pack runs in the gate, after the seats. So a drift refusal also costs the seats again.
- **Contributing factor, the advice is wrong for this case:** the refusal says "fix the change before the commit". The change is not at fault. The base is old.

## Analysis

- The gate tests a pair: the list of one tree and the code of another tree. When the two trees differ, the result describes neither tree.
- At `local`, each batch moves main and the runtime binary. So the drift comes back with each landing that adds a scanner package.
- The two refusals were not flakes. A directory that the tree lacks stays absent, so a rerun on the same base gives the same red (synthesis).
- The rebuild remedy works, but it has a cost and a risk. The cost is the seats again. The risk is a wrong merge, as the S3a rebuild showed.

## Approaches taken

1. Rebuild each unit on the current main with `git apply --3way`, and run its attesting seats again. It is chosen as the remedy in the run, for S3a and T1b.
2. Take the pack list from the tree under test, or intersect the list with the packages of the tree. Name the rest as base drift, with the rebuild command, before the seats run. The item proposes this.
3. Rebuild each unit in flight at each landing. The item lists this as the other design, to score in the fix design.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The console rebuilt S3a on `198cdf1545`. Its gate passed at 15:33Z, and it landed in `7bee2c019d`.
- The console rebuilt T1b on `7bee2c019d`. Its seats ran again, and its gate is pending.
- The console wrote the item `commit-gate-pack-drift-after-local-landing`. This change files it in the inbox.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when a unit on an old base gets one "rebuild on main" refusal before its seats, and no red pack after them.
- The item gives the red-first test. A unit whose base lacks a package of the current main gets a refusal. The refusal names base drift and the rebuild command.

## Open follow-up

- Build the fix of the item. It must not weaken a gate: the local batch still verifies the composed tip.
- Until the fix lands, rebuild each unit on the current main before its gate when a landing adds a scanner package.

## Lessons

- A gate must take its list and its code from the same tree. A list from a newer binary tests packages that the tree does not have.
- A refusal must name the cause it found. "Fix the change" is wrong when the base is old.
- Each local landing moves the runtime binary, so each unit in flight needs a check of its base against the binary.
