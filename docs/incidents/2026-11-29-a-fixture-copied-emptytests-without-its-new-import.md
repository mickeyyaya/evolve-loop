---
schema: incident-record/1
id: 2026-11-29-a-fixture-copied-emptytests-without-its-new-import
title: "A test fixture copied the emptytests package without its new gotreeskip import, so PR #1936 went red in CI"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [1936]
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

# A test fixture copied the emptytests package without its new gotreeskip import, so PR #1936 went red in CI

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

PR #1936 moved the Go walk skip rule of several packages into one new package, `internal/gotreeskip`. The package `internal/emptytests` now imports it. The test `TestRepoContractPack_RejectsALaneThatAddsAnEmptyTest` builds a fixture module from a copy of `emptytests`, and it copied no import of that package. The fixture did not compile, the pack reported no red, and the test failed in each CI job. The fix copies each module import of `emptytests` that the fixture needs.

## Trigger and level

- **Trigger:** the `required` workflow of PR #1936 went red in three Go jobs.
- **Impact:** PR #1936 stayed out of the boundary batch. No change reached main.
- **Level:** record. The console floor passed, and only CI found the failure, so a control did not catch it.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 20:20 | The console ships PR #1936 from the branch of item swr-10. The floor tested the changed packages and the whole-tree guards. | `src-08` |
| 20:35:49 | In the ubuntu job, `repocontract_emptytests_test.go:32` reports `reds=[]` with the diagnostic `no required module provides package .../internal/gotreeskip`. | `src-01`, `src-04` |
| 20:39:31 | The ubuntu job ends: `FAIL internal/phases/ship 111.317s`, then `make test-integration` exits 2. | `src-01`, `src-04` |
| 21:07:17 | The darwin job also ends with `panic: test timed out after 30m0s` in `cmd/evolve`, in the `DossierShow` mutant harness. PR #1947 moves that harness out of `cmd/evolve`. | `src-02` |
| 21:15:11 | Green: the fixture copies the module imports of `emptytests`, and the test passes on the branch. | `src-05` |
| 21:15:32 | Mutant: with the import copy removed, the test fails with the same diagnostic as CI. | `src-06` |
| 21:15:34 | The file is restored and compared byte for byte, and the `TestRepoContractPack_` tests pass. | `src-07` |
| 21:20:55 | The floor of the fix fails on `TestPackages_HoldEveryTestThatReadsTheWholeTree`. The fixed test now reads the whole tree, so the guard asks for it in `TreeReadingTests()`. | `src-09` |
| 21:21:47 | The test is in `TreeReadingTests()` of `internal/repocontract`, and the guard passes. The repo contract pack now runs this test for each lane. | `src-10` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`, each as `<sha256>.pr1936-<file>`. The bundle is not in this change, for the reason that the gc check record of 2026-11-29 gives.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `ubuntu-gates.txt` | `1f6a84771a8c1d33d48d34ae448e541be698982686d931bbe9a41277b5de0162` |
| `src-02` | `job-141481735188.txt` | `2be1d33f0a23dc4667a49ae257df3b82f9c11f8b0a344f834622f605ff2299a1` |
| `src-03` | `job-141481735086.txt` | `84feabb8bd89f15edd51e314c2270b08e0a4992357d05494fb60bd6ae3897e6e` |
| `src-04` | `ubuntu-extract.txt` | `bf9357fb2589a4dcc34141a1baa90c47b252b41b4f67e63498119b86712f2296` |
| `src-05` | `green.txt` | `880bbc1bfa8047649dc7ba44051267909aded2805968638f53cc3e218414cd24` |
| `src-06` | `mutant.txt` | `94d7006652d5c26664f46fcd8338d182dc3c9cac132a9b074063942c1a3f05b8` |
| `src-07` | `final-green.txt` | `4b5d3ebaf02431dc5467a907bb6ee98d310e84436d68f4db35dff443a7186446` |
| `src-08` | `gate-queue-1.txt` | `5f298e11360d81c27bc925b101d2bdff91f1b2c3dc7212caead466c4652d931a` |
| `src-09` | `f-g.txt` | `2840c8d77ddd5c6abd0f1ae9b6ca9cec555d9ed776ed49d19a5e6733502a125b` |
| `src-10` | `repocontract-after.txt` | `a289816a3342eaf8592e024910087b8afaecb497a40c32f5de091037e246dc5a` |

The CI line (`src-04`):

```text
repocontract_emptytests_test.go:32: the pack must go red for a lane that adds an empty test; got reds=[] diagnostic="internal/emptytests/emptytests.go:19:2: no required module provides package github.com/mickeyyaya/evolve-loop/go/internal/gotreeskip; ...
```

## Root cause and contributing factors

- **Root cause:** `copyEmptytestsPackage` in `go/internal/phases/ship/repocontract_emptytests_test.go` copied only the files of `emptytests`. PR #1936 added the import `internal/gotreeskip` to `emptytests`, and the fixture module did not hold that package.
- **Contributing factor:** a fixture that does not compile gives an empty red list, and the test reports "the pack must go red". The message does not name the build failure first.
- **Contributing factor:** the console floor tests the changed packages and the guards. `internal/phases/ship` holds a copy of `emptytests` as test data, but it is not a changed package, so the floor did not run it.

## Analysis

- **Symptom:** the ship package failed in three CI jobs (`src-01` to `src-03`).
- **Chain:** 1. `reds=[]` ← 2. the fixture module did not compile ← 3. the fixture held no `internal/gotreeskip` ← 4. the copier copied only the files of one package.
- **Escape:** the console floor selects packages by the changed files. The test read the source of one sibling package only. So the guard `TestPackages_HoldEveryTestThatReadsTheWholeTree` did not class it as a test that reads the whole tree. The repo contract pack thus did not run it for each lane.
- **Instance fix:** `copyEmptytestsPackage` copies the files of `emptytests`, then each module import of its non-test files, and their imports in turn.
- **Class fix (this change):** the copier reads the imports, so a later import of `emptytests` comes with the copy. The test is in `TreeReadingTests()`, so the repo contract pack runs it for each lane (`src-10`).
- **Class fix (open):** the guard also classes a test that reads the source of a sibling package, so such a test runs for each lane.
- **Regression test:** `TestRepoContractPack_RejectsALaneThatAddsAnEmptyTest`, red under the mutant that removes the import copy (`src-06`).

## Approaches taken

1. **Copy `gotreeskip` by name.** This fixes the instance, but the next import of `emptytests` breaks the fixture again.
2. **Copy the module imports that the files of `emptytests` declare.** This is the chosen fix.
3. **Copy the whole module into the fixture.** This also works, but it makes the fixture large and slow, and it hides which packages the pack needs.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The fix ships on the branch of PR #1936.
- The darwin timeout of `cmd/evolve` is the known near-limit failure that PR #1947 removes. If the darwin job of PR #1936 fails on it again, the console runs the failed job again after it reads the log.
- Open: the guard `TestPackages_HoldEveryTestThatReadsTheWholeTree` also classes a test that reads the source of a sibling package. The wave 194 retrospective files this action.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the `required` workflow of PR #1936 after the fix. The target is a pass of each Go job, except a darwin timeout in `cmd/evolve`.

## Lessons

- A fixture that copies the source of a package also copies the imports of that package, and it reads them from the source.
- A floor that tests only the changed packages misses a test that copies the source of a changed package.
