---
schema: incident-record/1
id: 2026-12-01-a-three-way-apply-merged-a-package-spec-wrong-with-no-conflict-marker
title: "A three-way apply of S3a merged a package spec wrong, with no conflict marker"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: [hub-union-merge-rule-keeps-stale-prose-on-a-three-way-apply]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A three-way apply of S3a merged a package spec wrong, with no conflict marker

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-12-01 at about 15:11Z, the console rebuilt the unit S3a on local main `198cdf1545` with `git apply --3way`. Git reported that `docs/architecture/packages/cmd-evolve.md` applied "cleanly". But the result kept a bullet that S3a removes (`hubRootOf`), and it added an old copy of a rerun bullet beside its updated form. The spec then contradicted itself. The independent verifier of workflow `wf_0241b6af-3a9` found the error with a per-file numstat compare. The console fixed the two lines with the Edit tool before the gate, and main `7bee2c019d` holds the correct text.

The cause is a union merge rule. The file `info/attributes` of the hub repository set `merge=union` for `docs/architecture/packages/*.md`. A true three-way merge of this file gives a conflict, and the union rule turns the conflict into a silent keep-both. At 22:32Z the operator removed the rule for the package specs. The status stays `open`, because no step compares a rebuilt diff with its patch, and the hub keeps the rule for `CHANGELOG.md`. The item `hub-union-merge-rule-keeps-stale-prose-on-a-three-way-apply` tracks the open part.

## Trigger and level

- **Trigger:** the verifier of `wf_0241b6af-3a9` gave the verdict FAIL with one HIGH finding. The numstat of `cmd-evolve.md` was 12 added and 3 removed lines in the original S3a diff, and 13 and 2 in the rebuild.
- **Impact:** nothing wrong reached main. The risk was that the spec of record of `cmd/evolve` lands with a stale bullet and a duplicate. No test checks a package spec for a stale or duplicate bullet. `TestDocsOfRecord_EveryNamedTestExists` reads the spec only for test names.
- **Level:** record. A tool reported success on a wrong merge, and the console uses the same rebuild step for each unit that a landing ejects.

## Timeline

The times are UTC on 2026-12-01. `fix.launched`, `decisions.tsv`, `landed.tsv` and `bootstrap/` are in `scratchpad/console-queue/`, the work folder of the console. The home path is shortened to `~`.

| Time | Event | Evidence |
|---|---|---|
| 15:11 | The gate of S3a on its base `378204b3ec` fails on scanner-pack drift. The [record of the gate pack drift](2026-12-01-the-commit-gate-refused-units-whose-base-lacked-a-newer-package.md) tells that incident. | `~/ai/claude/evolve-loop/dev/cl-local-first-s3a/.evolve/evidence/gate2.txt` |
| 15:11 | The console applies `bootstrap/s3a.patch` with `git apply --3way` on main `198cdf1545` in `dev/cl-local-first-s3a-m1`. Two code files conflict. `cmd-evolve.md` applies "cleanly". | `bootstrap/s3a.apply.txt` |
| 15:12 | The console starts workflow `wf_0241b6af-3a9`: a resolve agent, then an independent verifier. | `fix.launched`, row of 15:12:15Z |
| before 15:21 | The resolve agent resolves the two code conflicts. It reports 0 conflict markers and 47 staged files. | the journal of `wf_0241b6af-3a9`, result of `resolve:S3a` |
| before 15:21 | The verifier compares the numstat and the hunk bodies of the original diff and the rebuilt diff. It finds the wrong merge in `cmd-evolve.md`. | the journal, result of `verify:S3a` |
| 15:22 | The console fixes the two lines with the Edit tool. The numstat then equals the original, except two census rows that main needs. | `fix.launched`, row of 15:22:14Z |
| 15:33 | The gate of the rebuilt unit passes. | `decisions.tsv`, row of 15:33:16Z; `dev/cl-local-first-s3a-m1/.evolve/evidence/gate.txt` |
| 16:04 | Local batch 10 lands S3a. Local main is `7bee2c019d`. | `decisions.tsv`, row of 16:04:27Z; `landed.tsv` |
| 15:32 and 16:05 | The console uses the numstat compare again for the rebuilds of T1b and S4a: "numstat equal". | `fix.launched`, rows of 15:32:35Z and 16:05:45Z |
| 22:32 | The operator decides "Drop union for specs". The console removes the union rule for `docs/architecture/packages/*.md` and `docs/architecture/logic-first-delivery-design.md` from the hub file. It keeps the rule for `CHANGELOG.md` and `go/.apicover-enforce`, as append-only lists. | `decisions.tsv`, row of 22:32:12Z; the file time of `info/attributes`, 22:32:08Z |

The journal is `~/.claude/projects/<project>/<session>/subagents/workflows/wf_0241b6af-3a9/journal.jsonl`. It has the file time 15:21Z.

## Key logs

```text
Applied patch to 'docs/architecture/packages/cmd-evolve.md' cleanly.
Applied patch to 'go/cmd/evolve/cmd_cycle.go' with conflicts.
Applied patch to 'go/internal/phases/ship/ship.go' with conflicts.
U go/cmd/evolve/cmd_cycle.go
U go/internal/phases/ship/ship.go
```

Source: `bootstrap/s3a.apply.txt`, lines 3, 12, 46, 48 and 49 of 49.

```text
(2) Diffstat: the original (378204b3ec) shows 47 files, 3531 insertions(+), 166 deletions(-).
W (198cdf1545) shows 47 files, 3534 insertions(+), 165 deletions(-). Two files differ in numstat:
cmd-evolve.md (12/3 became 13/2) and entry_census_test.go (100/0 became 102/0).
(2) Lost S3a change: in W's staged cmd-evolve.md, line 1069 still holds the `hubRootOf` rerun
bullet that S3a removes, and line 1072 is a stale duplicate of main's line 1070. Result: FAIL.
```

Source: the journal, the `checks` of the result of `verify:S3a`, wrapped.

```text
docs/architecture/packages/*.md merge=union
CHANGELOG.md merge=union
docs/architecture/logic-first-delivery-design.md merge=union
go/.apicover-enforce merge=union
```

Source: `~/ai/claude/evolve-loop/.repo.git/info/attributes`, the whole file before the change of 22:32Z (4 lines). The review of 2026-12-02 read its file time as 2026-09-27T20:55Z, and the decision row of 22:32:12Z says "set 2026-09-27". Before the change, `git check-attr -a docs/architecture/packages/cmd-evolve.md` printed `merge: union` in this worktree and in `dev/cl-local-first-s3a-m1`. After the change, the file holds the lines of `CHANGELOG.md` and `go/.apicover-enforce` only.

## Root cause and contributing factors

- **Root cause, a union merge rule on a prose spec (verified):** until 22:32Z, the hub file `info/attributes` set `merge=union` for each `docs/architecture/packages/*.md` file. The tracked `.gitattributes` sets the union rule only for append-only registries, with the reason "parallel fleet lanes each add a line".
- **The conflict (verified):** S3a and main `198cdf1545` both changed the rerun bullets of one section. S3a removed the `hubRootOf` bullet, and its hunk held the old form of the "green record" bullet as context. Main had updated that bullet.
- **The proof (verified on 2026-12-02):** `git merge-file` of the three versions (base `378204b3ec`, main `198cdf1545`, the S3a tree) exits 1 with one conflict at line 1069. `git merge-file --union` exits 0. Its lines 1069 to 1072 are the four lines that the verifier found.
- **Contributing factor, the rebuild step trusts the exit of git:** the resolve agent checked for conflict markers. A union merge leaves no marker, so that check passed.
- **Contributing factor, many rebuilds:** on 2026-12-01 the console rebuilt units on a newer main several times. Batch 7 ejected T1a, gc-trim and verifylock, and the console rebuilt them "via apply --3way" (`decisions.tsv`, row of 12:36:13Z). S3a, T1b and five parked units followed.
- **Not verified:** who wrote `info/attributes`, and why it covers the package specs. No document in the repository names the file as a merge rule.

## Analysis

- Git did what its rules said. The rule, not the merge, is the defect: a package spec is prose, not an append-only list. A keep-both of two forms of one bullet is wrong for prose.
- The rule is not in the repository, so a reviewer of a diff cannot see it. Only the hub has it.
- The gate did not catch the error, and it cannot. No test checks a package spec for a stale or duplicate bullet. `TestDocsOfRecord_EveryNamedTestExists` reads the spec only for test names, and the stale bullet names a function (`hubRootOf`), not a test. A docs review reads the result, and the result looks complete.
- The numstat compare caught it, because a union merge keeps the lines that one side removes. The count of removed lines falls.
- A numstat compare checks the counts, not the text. The verifier also compared the hunk bodies, and the lesson below asks for both.

## Approaches taken

1. Read each hunk of the conflicted code files. The resolve agent did this, and it missed the prose file, because git reported it clean.
2. Compare the per-file numstat and the hunk bodies of the original and the rebuilt diff. The verifier did this. It is chosen, and the console ran it again in the next two rebuilds.
3. Fix the two lines with the Edit tool. It is chosen for this unit, and main `7bee2c019d` holds the correct text.
4. Remove the union rule for `docs/architecture/packages/*.md` from the hub file `info/attributes`. The operator chose it, and the console removed the rule at 22:32Z.
5. Compare the rebuilt diff with its patch by code after each apply, and refuse a kept or doubled line. It is the open class fix, in the item `hub-union-merge-rule-keeps-stale-prose-on-a-three-way-apply`. It also covers a file that keeps a union rule.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The console fixed `docs/architecture/packages/cmd-evolve.md` in `dev/cl-local-first-s3a-m1` before its gate. The unit landed in `7bee2c019d`.
- On 2026-12-02, `git apply --numstat` of `bootstrap/s3a.patch` and `git diff --numstat 198cdf1545 7bee2c019d` differ in one file only: `go/internal/phases/ship/entry_census_test.go`, 100 and 102 added lines. That is the expected census change.
- On main, `cmd-evolve.md` names `hubRootOf` only in the line that says it no longer exists (line 1050).
- The console compares the numstat in each later rebuild (T1b and S4a on 2026-12-01).
- At 22:32Z the console removed the union rule for the package specs and `docs/architecture/logic-first-delivery-design.md` from the hub file. The operator decided it (`decisions.tsv`, row of 22:32:12Z).
- Open: the item `hub-union-merge-rule-keeps-stale-prose-on-a-three-way-apply` tracks the compare by code after each apply, and the names of the hub rules that stay.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when no rebuilt unit lands a spec with a stale or duplicate bullet. No metric counts that yet.
- The check is `git check-attr merge docs/architecture/packages/cmd-evolve.md`. On 2026-12-02, after the change of 22:32Z, it printed `unspecified`. For `CHANGELOG.md` it printed `union`.

## Open follow-up

- The hub file keeps the union rule for `CHANGELOG.md` and `go/.apicover-enforce`, by the decision of the operator. Name each rule that stays, with its reason, in the tracked `.gitattributes` or in a document, so that a reviewer can see it. The item `hub-union-merge-rule-keeps-stale-prose-on-a-three-way-apply` holds this as its acceptance 3.
- Check each rebuilt unit that changes a file under the union rule. Compare its per-file numstat and its hunk bodies with its original diff. The five units that the console rebuilt at 21:05Z (T2b, T4b, T0, T3c and T5c) are not landed yet. The verify of the three units of 12:54Z found "diffs equal the originals plus main-required adaptations only" (`fix.launched`, row of 12:54:35Z).
- The T1b rebuild of 21:15Z was checked on 2026-12-02. The staged numstat of `dev/cl-10x-t1b-wave-suite-cap-m1` against `7bee2c019d` equals `git apply --numstat` of `bootstrap/t1b.patch` (14 files). Its three spec changes only add lines (5/0, 1/0 and 1/0), so the union rule did not change them.
- Find out if `git merge-tree` of the integration train reads the same `info/attributes`. If it does, the train can also merge a package spec with no conflict. This is not verified.

## Lessons

- A union merge rule fits an append-only list only. On prose, it turns each conflict into a silent keep-both.
- A merge rule outside the repository is invisible to review. Keep each merge rule in the tracked `.gitattributes`, with its reason.
- After a rebuild with `git apply --3way`, compare the per-file numstat and the hunk bodies with the original diff. Read each hunk of each file near a conflict. Do not trust "cleanly".
