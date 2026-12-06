---
schema: incident-record/1
id: 2026-11-29-a-design-doc-cited-a-test-that-was-not-on-main
title: "The issue-retro skill cited a test that was only on an open branch, and the doc-reading CI path did not select the check"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [1946]
items: []
actions:
  - {id: A1, type: prevent, owner: console, item: "", pr: 1946, done: "issue-retro cites PR #1929 instead of an unmerged test name", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The issue-retro skill cited a test that was only on an open branch, and the doc-reading CI path did not select the check

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

The skill `issue-retro` cited the regression test of PR #1929 by its name in its worked example. That test is in PR #1929, which is not on main. CI tests each PR on its own tree, so the check `TestDocsOfRecord_EveryNamedTestExists` failed in two Go jobs of PR #1946. The fix names the test by its PR.

Two controls let the issue through. The console floor of the design set ran no doc-reading Go test. `evolve ci docs-tests` does not select this check for these paths.

## Trigger and level

- **Trigger:** the `required` workflow of PR #1946 went red in two Go jobs.
- **Impact:** PR #1946 stayed out of the boundary batch. No change reached main.
- **Level:** record. A document changed, and two controls did not catch the issue.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 20:56 | The console ships PR #1946, the design set of the wave retrospective. Its floor ran the guidance, skills, index, STE and link checks. It ran no Go test. | `src-06` |
| 21:11:22 | In the ubuntu job, `docsofrecord_test.go:17` reports that `skills/issue-retro/SKILL.md` cites a test that no test declares. | `src-01` |
| 21:48:07 | The console runs the check on the branch, and it fails with the same message. | `src-03` |
| 21:48:28 | The skill names the test as "the regression test of PR #1929", and the check passes. | `src-04` |
| 21:49:46 | `evolve ci docs-tests` over the changed paths of the branch selects no test of `internal/repocontract`. | `src-05` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`, each as `<sha256>.pr1946-<file>`.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `ubuntu-gates.txt` | `33c806f56c9b5059c4a839b61697bad628fc4137b2dc5dc585bc39ca1574785b` |
| `src-02` | `go127.txt` | `cdfe86853ae4f0f0a9b0a725ae7143e02aab23b60a84100ec4a22ea9132fd5ff` |
| `src-03` | `docsofrecord-local.txt` | `11fc57a905645e8ef285848b0f0685ba6f2f254278623bec606f5e509899f01f` |
| `src-04` | `docsofrecord-local-after.txt` | `cf3b85642e2b4e7d9461eb565f7051873da1b9e1f2118d5df84e4a15c38d00c2` |
| `src-05` | `docs-tests-selection.txt` | `fbd57204df6bdb08aebeb57aeebd3833b35df5b15a72b3d11475b83e5778cd5a` |
| `src-06` | `ship-chain.txt` | `8e0c25e9a241e3adce8f4ece7d2990fafee888f17d5b517807c65d0120c8595d` |

The CI line follows. `<the test of PR #1929>` replaces the test name, because the check refuses a record that names a test that is not on main. The verbatim line is in `src-01`.

```text
docsofrecord_test.go:17: skills/issue-retro/SKILL.md cites <the test of PR #1929>, which no test declares; write the test or fix the name, never add a baseline row
```

## Root cause and contributing factors

- **Root cause:** the worked example of the skill named a test of an open PR. The test does not exist on the tree of PR #1946.
- **Contributing factor:** the console floor of a docs change ran the document checks, but no Go test that reads the documents.
- **Contributing factor:** `evolve ci docs-tests` selects the doc-reading tests by path. For the paths of this PR, it selects no test of `internal/repocontract` (`src-05`). The full Go jobs ran only because the PR also changes JSON files.

## Analysis

- **Symptom:** two Go jobs failed on `TestDocsOfRecord_EveryNamedTestExists` (`src-01`, `src-02`).
- **Chain:** 1. the check failed ← 2. the skill cites a test name ← 3. the test is only on the branch of PR #1929 ← 4. the author named a test that was not on main.
- **Escape:** the console floor ran no doc-reading Go test. The CI docs path does not select this check for a change under `skills/`.
- **Instance fix:** the skill names "the regression test of PR #1929".
- **Class fix (open):** the console floor of a docs change runs the tests that `evolve ci docs-tests` selects, and also `TestDocsOfRecord_EveryNamedTestExists`.
- **Class fix (open):** `evolve ci docs-tests` selects `TestDocsOfRecord_EveryNamedTestExists` for each changed file that the check reads.
- **Regression test:** `TestDocsOfRecord_EveryNamedTestExists`, red on the branch before the fix (`src-03`) and green after it (`src-04`).

## Approaches taken

1. **Wait for PR #1929 to merge.** The cite then resolves, but CI tests each PR alone, and a later rebase can break it again.
2. **Name the test by its PR.** This is the chosen fix. The reader can find the test, and the check does not need it on main.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console |  | #1946 | issue-retro cites PR #1929 instead of an unmerged test name | done |
<!-- GENERATED:actions END -->

- The fix ships on the branch of PR #1946.
- Open: the two class fixes above. The wave 194 retrospective files them as inbox items.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the `required` workflow of PR #1946 after the fix. The target is a pass of each Go job.

## Lessons

- A document of record names only a test that is on main, or it names the PR of the test.
- A docs change still needs the Go tests that read the documents. The document checks alone do not run them.
