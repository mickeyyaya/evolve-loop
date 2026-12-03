# Plan: the signal-codes check reads the document of the tree that it runs in

- **Status:** proposed, 2026-11-29.
- **Item:** `ship-race-starves-a-slow-cycle` (inbox, kind `bug`, filed 2026-11-07). This plan splits the item and designs the part that is still open.
- **Related records:** [ADR-0172](../architecture/adr/0172-the-audited-change-carries-over-up-to-three-moved-mains.md) (the carry over moved mains), [concurrent-cycle-landing-2026-10.md](concurrent-cycle-landing-2026-10.md) (the landing design), [verify-lock-holder-budget-2026-11.md](verify-lock-holder-budget-2026-11.md) (wave 185, which names cycle 2586 at F8).
- **Base:** `origin/main` at `ade365123`.

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Split of the item](#3-split-of-the-item)
4. [Goals and non-goals](#4-goals-and-non-goals)
5. [Candidate designs](#5-candidate-designs)
6. [Decisions](#6-decisions)
7. [Components](#7-components)
8. [Order](#8-order)
9. [Verification](#9-verification)
10. [Risks](#10-risks)
11. [Open questions](#11-open-questions)
12. [Sources](#12-sources)

## 1. Request

The item has the title "A cycle that loses the ship race re-audits, loses again, and fails after 5 tries". It has two acceptance lines (filed by the console):

1. "A wave reports the number of re-audits that a ship race caused."
2. "A re-audit judges the same rebased tree as the kernel verdict." The line names cycle 2586 of 2026-11-21. There the auditor ran predicate 006 by hand on the stale lane tree `80cc0a6e`. The kernel verdict on the rebased tree `b48504b2` was PASS (270 green, 0 red). The orchestrator sealed `infra-systemic`.

The triage verdict is design-first. Line 2 does not say how to test it, and the file that it names (`go/internal/phases/ship/gitops.go`) is not where the defect is.

## 2. Facts

Terms: the **lane** is the git worktree of one cycle. The **kernel verdict** is the `acs-verdict.json` that the kernel writes from the rebased tree. A **moved main** is a `main` that a peer cycle advanced during the audit.

| Id | Fact | Source |
|---|---|---|
| F1 | A ship error on a moved main takes the path `rebind` when the audit is carried, or `reaudit` when the phase is audit. | `go/internal/core/head_moved_rebind.go:195-201` |
| F2 | The wave report counts `MovedMainCarries` and `MovedMainReaudits` for each cycle. | `go/internal/wave/facts.go:284-288` |
| F3 | A test proves the count: two `reaudit` events give `MovedMainReaudits == 2`, and `rebind` is not counted. | `go/internal/wave/handoff_test.go:27-40` |
| F4 | ADR-0172 carries an audited change over up to three moved mains with no second audit. It records that the wave report counts both paths. | `docs/architecture/adr/0172-the-audited-change-carries-over-up-to-three-moved-mains.md` (Decision 2 and 6) |
| F5 | `signalDocRoot` returns `sourceRoot()` as soon as `EVOLVE_WORKTREE_ROOT` or `EVOLVE_PROJECT_ROOT` has a value. It asks git for the root of the current directory only when both are empty. | `go/cmd/evolve/cmd_signals.go:86-94` |
| F6 | `sourceRoot()` returns the worktree root when that key is set. Otherwise it returns `EVOLVE_PROJECT_ROOT`, or the current directory. | `go/cmd/evolve/cmd_subagent.go:502-507` |
| F7 | `signals codes check` compares the document at that root with `signalcenter.RenderCodes()`, which is the registry linked into the running binary. | `go/cmd/evolve/cmd_signals.go:41`, `go/cmd/evolve/cmd_signals.go:53-55` |
| F8 | `resolveRepoRoot("")` runs `git rev-parse --show-toplevel` in the current directory. | `go/cmd/evolve/cmd_names.go:74-83` |
| F9 | The sibling lint command already prefers a worktree key, then git, and uses `EVOLVE_PROJECT_ROOT` only when git fails. | `go/cmd/evolve/cmd_docs.go:139-148` |
| F10 | Tests cover the unset-env cases (a module subdirectory and a directory outside git). No test sets `EVOLVE_PROJECT_ROOT` alone. | `go/cmd/evolve/cmd_signals_test.go:150-166`, `go/cmd/evolve/cmd_signals_test.go:95-109` |
| F11 | The consumed item for cycle 2586 records the cause: `audit-stdout.clean.txt:3` sets `EVOLVE_PROJECT_ROOT` without `EVOLVE_WORKTREE_ROOT`. The check then read the document of `main` `bb188fc77` against the binary of lane `cfdb5f97d`. The same record says the ship-race roots are fixed by #1616 and #1617. | `.evolve/inbox/consumed/pipeline-defect-infra-systemic-cycle2586.json` (runtime checkout; read-only) |

*Implication of F1 to F4:* acceptance line 1 is met on `main`. The wave report counts re-audits per cycle, and a ship that loses the race rebinds without a re-audit for up to three moved mains.

*Implication of F5 to F7:* the check can compare two different trees. The binary comes from the lane. The document comes from `EVOLVE_PROJECT_ROOT`, which is `main`. After a rebase, `main` has new signal codes that the lane binary does not have. The check then reports drift that does not exist in the rebased tree. This matches cycle 2586 (F11).

*Implication of F10:* nothing fails today if someone leaves this branch as it is.

## 3. Split of the item

| Part | State | Evidence |
|---|---|---|
| Acceptance 1, the count of re-audits that a ship race caused | Done on `main` | F2, F3 |
| Starvation of a slow cycle (the `fix` text of the item) | Cured by the identity carry (ADR-0172); the item `fix` names the same idea as "rebase and re-verify without a full re-audit" | F1, F4 |
| Acceptance 2, as written | Not testable. It does not name the command, the environment or the tree. | triage |
| Acceptance 2, rewritten (this plan) | Open: the defect of F5 to F7 | F5, F6, F10 |

Rewritten acceptance 2: `evolve signals codes check`, run with `EVOLVE_PROJECT_ROOT` set and `EVOLVE_WORKTREE_ROOT` unset, from a directory inside a lane worktree, reads the `docs/architecture/signal-codes.md` of that lane.

The console must re-file the item with the two parts split before a builder starts. This plan is the design for the second part.

## 4. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1 | The check reads the document of the tree that holds the running directory | the red test of C1 passes |
| G2 | A hand run by an auditor and the kernel run give the same result on the same tree | no cycle seals `infra-systemic` from this cause |
| G3 | No new failure for callers that set `EVOLVE_WORKTREE_ROOT` | `TestRunSignals_DispatchesAgainstTheSourceRoot` stays green |

Non-goals: no change to the ship path, to `gitops.go` or to the audit prompt. No change to how the count of re-audits is made. No new environment key.

## 5. Candidate designs

Scores: 3 is best, 1 is worst. The winner has the highest total.

| Criterion | A: git root of the current directory wins when no worktree key is set | B: the auditor prompt exports `EVOLVE_WORKTREE_ROOT` | C: the check compares a digest that the binary embeds | D: the check refuses to run when the binary and the document differ in tree |
|---|---|---|---|---|
| Fixes the cause for every caller (a hand run, a script, a hook) | 3 | 1 | 3 | 2 |
| Size of the change | 3 (one function) | 2 (prompt and tests in another package) | 1 (build step, new generated file) | 1 (needs a tree id in the binary) |
| Risk to existing callers | 2 (a changed order) | 3 | 1 | 2 |
| Matches an existing pattern in the repository | 3 (F9) | 2 | 1 | 1 |
| Can a red test prove it | 3 | 2 (a prompt is text) | 2 | 2 |
| **Total** | **14** | **10** | **8** | **8** |

- **A** changes `signalDocRoot` only. The git root of the current directory beats `EVOLVE_PROJECT_ROOT`. `EVOLVE_WORKTREE_ROOT` still beats both.
- **B** fixes one caller. The next hand run from another prompt, script or seat brings the defect back. This is the fix at the symptom.
- **C** removes the need to find a document, but it moves the check into the build. It adds a generated file and a second source of truth for the codes.
- **D** turns a wrong pass or fail into a refusal. That is loud, but the auditor still cannot get a true answer.

## 6. Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D1 | Change `signalDocRoot` to this order: `EVOLVE_WORKTREE_ROOT`, then the git root of the current directory, then `sourceRoot()` | F5 to F8 show the order is wrong. F9 shows the same order in `steLintRoot`. | B: it fixes one caller (score 10). C and D: larger and no better (score 8). |
| D2 | Keep `sourceRoot()` as the last step | A run outside git (F10, `cmd_signals_test.go:161`) must still work | Fail when outside git: breaks that test |
| D3 | Change no other file under `go/` | The defect is in one function. The test goes in the test file next to it. | Edit `sourceRoot()`: other callers use it. Not traced. |
| D4 | Do not edit `gitops.go` | Its name in the item was a guess. F1 to F4 show the ship race has its cure elsewhere. | Edit it: no defect there |

Consequence, good: a hand run from any lane directory judges the lane. Consequence, bad: a run with `EVOLVE_PROJECT_ROOT` set from a directory inside another git repository now reads that repository. The change in D1 is what we want in a lane, and the console runs `evolve` from its own tree. Change D1 if a caller needs the project root while it stands in a different repository. No such caller is known; C1 lists the callers to check.

Worked example. Lane `cfdb5f97d` sits behind `main` `bb188fc77`. `main` has one more signal code.

Today the auditor runs `EVOLVE_PROJECT_ROOT=<main> evolve signals codes check` from the lane. The binary has N codes and the `main` document has N+1. The check exits 2 ("stale vs the code registry"). After D1 the check reads the lane document, which has N codes, and exits 0.

## 7. Components

| Id | Component | Red test first | Owner |
|---|---|---|---|
| C1 | `signalDocRoot` prefers the git root of the current directory when no worktree key is set | `TestSignalsCodes_ProjectRootAloneDoesNotOverrideTheLaneDoc` in `go/cmd/evolve/cmd_signals_test.go`: set `EVOLVE_PROJECT_ROOT` to a fixture with a stale document and unset `EVOLVE_WORKTREE_ROOT`. Change into a second git fixture whose document is current. Assert that `check` returns 0 with "in sync". It fails on today's code with exit 2. | console builder |
| C2 | Keep the old behaviors | The existing `TestRunSignals_FindsRepoDocFromModuleSubdirWhenEnvsUnset`, `TestRunSignals_FallsBackToCwdWhenOutsideGitAndEnvsUnset` and `TestRunSignals_DispatchesAgainstTheSourceRoot` stay green | console builder |
| C3 | The worktree key still wins | `TestSignalsCodes_WorktreeKeyBeatsTheCurrentDirectory`: set the key to fixture X, change into fixture Y, and assert that `check` reads X | console builder |
| C4 | The project root still serves a run outside git | `TestSignalsCodes_ProjectRootServesARunOutsideGit`: set `EVOLVE_PROJECT_ROOT` to a fixture, change into a plain temporary directory, and assert `check` reads the fixture | console builder |
| C5 | Mutant check | Restore the old first branch (return `sourceRoot()` when either key is set). The test of C1 must turn red. Record the command and the result in the build report. | console builder |

The size is S. The change touches `go/cmd/evolve`, so the builder follows the `cmd/evolve` admission rules in [admission-cmd-evolve-cell-2026-11.md](admission-cmd-evolve-cell-2026-11.md). The file is not a protected surface (triage).

## 8. Order

1. The console re-files the item as two items (section 3) and marks acceptance 1 done. Reason: a builder must not build against the old text.
2. Write C1, C3 and C4 and run them. C1 must fail. Reason: it proves the defect before the fix.
3. Change `signalDocRoot` (D1).
4. Run C2 and C5.

## 9. Verification

Commands, from `go/`, with the seams that the repository uses for `cmd/evolve` tests (never a bare `go build`):

- `go test ./cmd/evolve -run Signals -count=1`: all pass, and C1 is red before step 3.
- The mutant of C5 turns C1 red.
- Wave 185 is the baseline: cycle 2586 sealed `infra-systemic` once from this cause (F11). Success means zero such seals in the next ten waves. This is a measure over time, not a unit test, and the unit test cannot prove it.

## 10. Risks

| Risk | Control |
|---|---|
| A caller relies on `EVOLVE_PROJECT_ROOT` while it stands in another repository | Before the build, the builder lists each caller of `signalDocRoot` (`go/cmd/evolve/cmd_signals.go:41` is the only one on `origin/main`). |
| The auditor still uses a different tree for the binary | Out of scope. The plan fixes the document, not the binary. See open question Q1. |
| Git is slow or missing in a seat | `resolveRepoRoot` already falls back to `sourceRoot()` (D2). |

## 11. Open questions

- Q1. Does the auditor prompt still export `EVOLVE_PROJECT_ROOT` without `EVOLVE_WORKTREE_ROOT`? The consumed record says it did in cycle 2586 (F11). The builder checks the current prompt before the build. If it does, the console decides if B is worth adding as a second change. D1 stands without it.
- Q2. Does another command read `EVOLVE_PROJECT_ROOT` first and share this defect? The builder greps the commands of `go/cmd/evolve` and files an item for each. This plan does not change them.

## 12. Sources

Outside practice, searched 2026-11-29. The result is thin, so the plan rests on the local facts.

- Fuchsia `hermetic-env` finds the root by walking up from the working directory, not from the location of the script: [fuchsia.googlesource.com/fuchsia/+/refs/heads/main/scripts/hermetic-env](https://fuchsia.googlesource.com/fuchsia/+/refs/heads/main/scripts/hermetic-env).
- OpenTelemetry build-tools find the root from the working directory: [pkg.go.dev/go.opentelemetry.io/build-tools/internal/repo](https://beta.pkg.go.dev/go.opentelemetry.io/build-tools/internal/repo).
- Bazel hermeticity: a build must not depend on ambient state outside the build: [bazel.build/basics/hermeticity](https://bazel.build/basics/hermeticity).
- Merge queues pay CI time again when a speculation fails: [mergify.com/learn/merge-queue/speculative-merging](https://mergify.com/learn/merge-queue/speculative-merging). The search found no source on starvation, so the ship-race point rests on F1 to F4.
