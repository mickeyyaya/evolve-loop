# internal/harnessversion

> Spec of record: [loop-eval.md](../loop-eval.md) section 9 (the judge that the loop cannot edit), rule 3. Decision: [ADR-0179](../adr/0179-the-loop-is-judged-by-an-eval-that-measures-each-change-at-the-layer-where-it-acts.md). Plan row: [loop-eval-2026-12.md](../../plans/loop-eval-2026-12.md), slice P0c.

## Purpose

`internal/harnessversion` gives the version of the judge surface. Each change of the judge surface starts a new harness version and new baselines. A reading from before the change and a reading from after it must not be compared as one series. The version tells them apart.

## Design

- **`Of(root)`.** The function lists the committed tree at `HEAD` through git (`git ls-tree -r -z HEAD`) and returns a SHA-256 digest as 64 hex characters. It never reads the working tree.
- **The judge files.** A file is a judge file in two cases:
  - `guards.ClassOf` gives the class `audit-verdict` for its path.
  - Its path is under one of the metric reader directories in the variable `metricReaderDirs`. The table of [loop-eval.md](../loop-eval.md) section 9 is the source of that list. The test `TestHarnessVersion_TheMetricReadersAreTheRowOfTheSpecTable` fails when the list and the row are not the same.
- **The digest input.** The digest takes the committed judge files in the sorted order of the listing. For each file it takes the path, a zero byte, the git blob id and a new line. A rename, an added file, a removed file and a changed byte each change the version once the change is committed.
- **What never counts.** Runtime state, an ignored file, an untracked file and an uncommitted edit are not in the listing. The class `audit-verdict` also protects host runtime state, for example `.evolve/build-explanation-contracts/`. A cycle writes there each time, and the version must not move with it. A symbolic link and a submodule are skipped.
- **Errors.** A root that is not a git repository, and a repository with no commit, give an error. The cause is in the message.
- **No environment, no clock.** The function reads only the git object store of `root`.

## Wiring

- `cmd/evolve/experiments_wiring.go` passes `harnessversion.Of(projectRoot)` to `core.WithExperiments` as the `HarnessVersion` source.
- The stamp in `internal/core/experiment_storage.go` calls it once, at the first write of the cycle state. The run record gets `harness_version`. `core.ExperimentStampFromWorkspace` projects it, and the bridge writes it on each `llm-calls.ndjson` line.
- A failure of the function fails the first write, so a cycle never starts with an unknown judge.

## Invariants

- The package is on the protected surface as an `audit-verdict` entry (`TestProtectedSurface_TheHarnessVersionPackageIsAnAuditVerdictEntry`). A lane that can edit it can hide a change of the judge.
- The version is the same for the same tree (`TestHarnessVersion_IsTheSameForTheSameCommittedTree`).
- The version changes with the committed judge code and with nothing else (`TestHarnessVersion_ChangesWhenACommittedJudgeFileChanges`, `TestHarnessVersion_ACommittedFileOutsideTheJudgeSurfaceDoesNotChangeIt`, `TestHarnessVersion_RuntimeStateAndUncommittedFilesNeverCount`, `TestHarnessVersion_AnIgnoredRuntimeStateFileNeverCounts`).

## Limits

- **The judge set follows the manifest.** The package lives outside `internal/guards`, because `guards` imports `core`, and `core` must not import `guards`. The wiring injects the function into `core`.
- **The listing reads the project root.** A cycle reads `HEAD` of the root of the project, not of its worktree. A change in a worktree reaches the version only after it lands.
- **The cost.** Each cycle start runs one git listing and one pass over its lines.
