---
schema: incident-record/1
id: 2026-11-29-a-gc-check-test-called-the-real-github
title: "A gc check test checked the real repository and called the real GitHub 587 times"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [1940]
items: []
actions:
  - {id: A1, type: prevent, owner: console, item: "", pr: 1940, done: "testDeps refuses host gh and TestMain fails on any refusal", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A gc check test checked the real repository and called the real GitHub 587 times

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

The test `TestRunGCCheck_CLIModesAndErrors` has a case for the cwd fallback of `evolve gc check`. The case gave no `--project-root`, and the test harness read the real working directory. So the case checked the real repository, not the test fixture. The branch check then called the real `gh` once for each branch: 587 calls and 316 s for one test.

The fix gives the case the fixture directory. The test harness now refuses the host `gh` and counts each refusal. `TestMain` fails the package run when the count is not 0.

## Trigger and level

- **Trigger:** the console saw that the `gccmd` tests were slow and called `gh` for `console/*` branches. The first note gave about 170 calls and 430 to 500 s. That note was not captured; the measured run below replaces it.
- **Impact:** each run of the `gccmd` tests used the GitHub token of the host and took more than 5 minutes. The wave 194 focus item `split-cmd-evolve-gccmd` puts this package in cycle floors, which run under the host verification lock.
- **Level:** record. A test read the host state and an outside service, and the cost reached the lanes.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 19:30:31 | The baseline run starts on `origin/main` `c84504636`. A `gh` wrapper on the `PATH` logs each call, then runs the real `gh`. | `src-02` |
| 19:35:39 | The last of 587 real `gh` calls: 312 `gh pr list` and 275 `gh api repos/{owner}/{repo}/rules/branches/<branch>`. | `src-02` |
| 19:35:40 | The test passes in 316.37 s. | `src-01` |
| 19:36:21 | Red: the new assertion asks for the fixture worktree `cycle-cli-1`. The report names the real branch `cycle-cd3ae73e-2242`, so the test fails. A `gh` stub that fails at once was on the `PATH`. | `src-03`, `src-04` |
| 19:36:36 | Green: the case gets the fixture directory as its cwd. The test passes in 1.01 s with 0 real `gh` calls. | `src-05` |
| 19:37:19 | The first class guard fails before its wiring: both gc routes of `testDeps` ran the real `gh`. | `src-06` |
| 19:38:03 | The first class guard passes. Its wrapper refused each command with the name `gh`. | `src-07` |
| 19:39:49 | Failed try: the package run fails. 8 `TestX11_*` tests put a fake `gh` first on the `PATH`, and the wrapper refused it too. | `src-08` |
| 19:43:21 | The second design refuses only the `gh` that resolves to the host binary. The package passes in 96 s with 0 real `gh` calls. | `src-09` |
| 19:43:41 to 19:44:07 | Mutants A and B turn the guard red. The file is restored and compared byte for byte, and the guard passes. | `src-10` to `src-12` |
| 19:59:09 | The architecture seat finds one HIGH and one MEDIUM. HIGH: a mutant of the absolute-path branch lives. MEDIUM: the record said a test "fails at once", but the code turns a refusal into an empty result. | `src-20` |
| 20:04:22 | The refusals are counted, and `TestMain` fails the run when the count is not 0. The run fails: 7 tests of the dev worktree route caused 14 refusals. Each faked only the open pull-request lookup. | `src-13` |
| 20:07:32 | Failed try: `testDeps` gives all four lookups a fake with no source. 3 tests fail, because they script pull requests with a fake `gh` on the `PATH`. | `src-14` |
| 20:10:11 | The lookups refuse the host `gh` again, and the 7 tests fake the other three lookups. The guard fails on its own old count of 4. | `src-19` |
| 20:12:07 | The guard expects 8 refusals. The package passes in 96 s, with 0 real `gh` calls and 0 refusals outside the guard. | `src-15` |
| 20:12:31 | Mutant D (the host check never true) turns the guard red, also for the host path given as a full path. | `src-16` |
| 20:12:46 | Mutant C (the runner refusal not counted) turns the guard red. | `src-17` |
| 20:12:49 | Both tests pass on the restored file. | `src-18` |
| 20:28:19 | The round-2 architecture seat finds one HIGH: a third route. `newGCRun` sets its runner to `sysexec.DefaultRunner`, so the full `gc` run and the salvage scope do not use the refusing runner. | `src-21` |
| 20:29:22 | The guard gets the third route `gc run` and fails before the wiring: that route ran the host `gh`. | `src-22` |
| 20:32:40 | `Deps` gets one `Exec` runner, and `newGCRun` reads it. `testDeps` sets the refusing runner once for the three routes. The package passes in 138 s, with 0 real `gh` calls and 0 refusals outside the guard. | `src-23` |
| 20:35:02 | Mutant E (`newGCRun` sets `sysexec.DefaultRunner` again) turns the guard red. The file is restored and compared byte for byte. | `src-24` |
| 20:35:04 | The guard and the gc check tests pass on the restored file. | `src-25` |

## Key logs

Each `src-NN` id names one evidence source. The bundle is not in this change. `evolve issue check` refuses each copy, because its entropy scan flags Go test names and absolute paths. The wave 194 retrospective records this defect of the evidence store. Until that fix lands, the sources are in the hub backup store `backups/incident-evidence/`, each as `<sha256>.<file>`:

| Id | File | sha256 |
|---|---|---|
| `src-01` | `baseline-test.txt` | `3e1cac1cb6ec149aff4ea1d8240829c357576c0d3704ee5af98ade2332ad556a` |
| `src-02` | `baseline-gh-calls.tsv` | `0ed1aaf2117de06f0f798c22720e43bea2a920804cf25a749eb6b600ffa8db1d` |
| `src-03` | `red-test.txt` | `f5a7e5f5defa8aec7fdfa00333ebec5ff0abc3932e9cb68642910c4211227c83` |
| `src-04` | `red-gh-calls.tsv` | `efcf0fd49f2d34863ff1276378eb146f4cf79a58afc99c1bc8e768e00bfdf587` |
| `src-05` | `green-test.txt` | `6a21a333f188a3f9071b70c86ed5229ba5d7dd82abadd1908b57037f0b8a690f` |
| `src-06` | `class-red.txt` | `590588a933f503100d45a5d74af1832805d52582d6bdd62ca0fad314f4abdc51` |
| `src-07` | `class-green.txt` | `e5089eff1fccc45982b635d5a9cd6c4b32dd8f5682ecb535b096fa19394a6ce0` |
| `src-08` | `pkg-run-blunt-fix.txt` | `2686303c9750851f790dbc9abf1ea30ba50f4a3c3aac18a9de219a3f5706c7e1` |
| `src-09` | `pkg-run-final.txt` | `4815f0e73886569220b24867539b7c3e7c969f72993c3abb3ea326843ca020df` |
| `src-10` | `mutant-a.txt` | `b045a2d7a475ff6b847222dae2b5d62700c3fb0dcd8290b8aa85077a0b3512bf` |
| `src-11` | `mutant-b.txt` | `ed477c938e4e1543d62df473d8c6b857836e95e277b28d63cdd904ab9fc29aba` |
| `src-12` | `final-green.txt` | `7d5859a40cb3006f412ae21f814d668efa886fc93034debf1c022c727af7691f` |
| `src-13` | `pkg-test3.txt` | `ac95262d9bb90d556cf1ad71068c1e199125bc6cdd72041ebbcc75c5217ed8e1` |
| `src-14` | `pkg-test4.txt` | `cc2b355ed1ee658b663c2c7a309d4840403c508a073936d68d25767deee4cef1` |
| `src-15` | `pkg-test6.txt` | `93a580b2726acc24720445c47251164222d05e5790e50072a3a199ce552bffa2` |
| `src-16` | `mutant-d.txt` | `8d5ca98a61d2c5a0c1289d8f4547950a67c8b250b779a4534df13be295867667` |
| `src-17` | `mutant-c.txt` | `6aa9e044991246e1eba1642a1c6bc170aaadfd89eca0e813b9187223ba081313` |
| `src-18` | `final-green2.txt` | `aa0cfdc94df1e67097aa0c7c456801e121e63ad595c8aaff2d7b2bb93c6b1b1a` |
| `src-19` | `pkg-test5.txt` | `bba7ed881a011cdbd2876379cd20a9479c74c9992f71e00e0acce0ff5a21cf5e` |
| `src-20` | `seat-arch1.json` | `f2c12809bc738302f0143175f95158dc8708719c15f477a19b40cbd375cdeacc` |
| `src-21` | `seat-arch2.json` | `baf783f01576229993f99ab8d271db568668eb5b89d9823980926a336a577d30` |
| `src-22` | `r3-red.txt` | `77a951bdab5b46208e801287359ce16cc64d65c1bb363fe94b646941c81a342b` |
| `src-23` | `pkg-test7.txt` | `3d95dd652a6e2890ff0690e61fb168ebaa81f35191d2693a3a40a72e6d5bcb33` |
| `src-24` | `mutant-e.txt` | `0083c8dedfea52f7e983f5068b4c5906c6b4982663bc4aca9878ba63ffe1b28f` |
| `src-25` | `final-green3.txt` | `c98ca1370f775a6b22640fabc467be123e373960baa1fe0531dbf30d8b7c07f2` |

The red run (`src-03`):

```text
--- FAIL: TestRunGCCheck_CLIModesAndErrors (5.87s)
    cmd_gc_check_test.go:75: cwd fallback rc=0 stdout="{\"checks\":[{\"name\":\"worktrees\",\"items\":[{\"subject\":\"cycle-cd3ae73e-2242\",\"action\":\"delete-branch\",\"rule\":\"worktree.branch_landed\", ...
```

The loud check on the old tests (`src-13`):

```text
TestMain: 14 call(s) of the host gh were refused; give each gh route of the test a fake
FAIL	github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd	162.835s
```

## Root cause and contributing factors

This section describes the code at `c84504636`, before the fix.

- **Root cause:** the cwd fallback case called `runGCWith([]string{"check", "--json"}, ...)` (`go/internal/cli/gccmd/cmd_gc_check_test.go:74`). `testDeps().Getwd` returns `os.Getwd` (`go/internal/cli/gccmd/host_test.go:19`), so the fallback resolved the real repository.
- **Contributing factor:** `testDeps` gave the gc routes the real runner `sysexec.DefaultRunner`. The branch check builds `gc.GhRemoteAPI` on that runner (`go/internal/gc/branchsweep.go:448`), so nothing in the harness stopped a call to GitHub.
- **Contributing factor:** the case asserted only the exit code. A check of the real repository also exits 0, so the case passed for the wrong reason.
- **Contributing factor:** 7 tests of the dev worktree route faked the open pull-request lookup only. Their other three lookups ran the host `gh` in a fixture directory, and the route turned the failure into "unavailable".

## Analysis

- **Symptom:** one test took 316 s and made 587 GitHub calls (`src-01`, `src-02`).
- **Chain:** 1. 587 `gh` calls ← 2. the branch check ran on the real branches (`branchsweep.go:448`) ← 3. the cwd fallback read the real directory (`host_test.go:19`) ← 4. the case gave no fixture cwd and asserted only the exit code.
- **Escape:** the harness gave each test the real runner. The gc code turns a `gh` error into an empty result, so no test failed when it reached GitHub.
- **Instance fix:** the case calls `runGCCheckWith` with the fixture directory as its cwd. It asserts that the report names `cycle-cli-1`.
- **Class fix:** `Deps` has one `Exec` runner, and `newGCRun` reads it. `testDeps` sets a runner that refuses a `gh` that resolves to the host binary, and counts each refusal. The worktree route, the dev worktree route and the `gc` run use that one runner. The four pull-request lookups refuse the host `gh` the same way. A `gh` that a test makes still runs. `TestMain` fails the package run when the count is not 0.
- **Regression tests:** `TestRunGCCheck_CLIModesAndErrors` (red without the instance fix, `src-03`). `TestTestDeps_TheGCRoutesRefuseTheHostGhAndRunEveryOtherCommand` (red under mutants A to E, `src-10`, `src-11`, `src-16`, `src-17`, `src-24`). `TestMain` (red on the old tests, `src-13`).

## Approaches taken

1. **Change only the case.** This removes the 587 calls. But the next test that reaches the real repository calls GitHub again.
2. **Refuse each command with the name `gh`.** This failed: the tests that script GitHub with a fake `gh` went red (`src-08`).
3. **Give all four lookups a fake with no source.** This failed: 3 tests script pull requests with a fake `gh` (`src-14`).
4. **Refuse only the host `gh`, count each refusal, and fail the run on a count above 0.** This is the chosen fix. A test-made `gh` still runs, and a test that reaches the host `gh` fails loudly.
5. **Put a fake `gh` first on the `PATH` in `TestMain`.** This also blocks GitHub. But it changes the environment of each test, and approach 4 changes only the injected functions.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console |  | #1940 | testDeps refuses host gh and TestMain fails on any refusal | done |
<!-- GENERATED:actions END -->

- The fix, the guard and the loud check ship in one console PR from branch `cl/gc-check-test-calls-no-real-gh`.
- The package note of `internal/cli/gccmd` states the rule as an invariant: no package test runs the host `gh`.
- Open (round-2 MEDIUM, `src-21`): the four pull-request lookups of the dev worktree route pick their binary and runner in production code. The test harness repeats that choice. A follow-up gives the lookups the injected runner, and then removes `refuseRealGhLookup`.
- The two index rows of this record go in the wave 194 retrospective change, with the evidence bundle. Another open change adds rows at the same place in `REGRESSION-COVERAGE-INDEX.md`. Two such changes conflict in the integration batch.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is a run of the whole `gccmd` package with the logging `gh` wrapper on the `PATH`. The target is 0 real `gh` calls and 0 refusals outside the guard.
- The run at 20:32:40 measured 0 calls, 0 refusals and 138 s for the package (`src-23`). The baseline was 587 calls and 316 s for one test.

## Lessons

- A test of a fallback path gives the fallback a fixture input. It asserts a fact that only the fixture can make, because an exit code does not show which input the code read.
- A test harness refuses each outside service by default, and it makes the refusal loud. Code that turns an error into an empty result hides a refusal.
- A guard that refuses by name also refuses the fakes that tests inject. Refuse the real binary by its resolved path. Run the whole package before you claim a class fix.
