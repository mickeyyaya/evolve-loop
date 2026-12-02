# internal/recoveryretro

> Spec: [recovery-retrospective.md](../recovery-retrospective.md). Decision: [ADR-0151](../adr/0151-the-host-writes-a-retrospective-document-for-each-recovery-and-each-judgment-lesson.md). Plan: [recovery-retrospective-2026-10](../../plans/recovery-retrospective-2026-10.md) (C1 to C4).

## Purpose

`internal/recoveryretro` renders two documents from records. A recovery document shows each try of an item that failed two or more times and then shipped. A judgment-lesson document holds one `cycle-<N>-judgment-<phase>` carryover todo. Each document has a sibling lesson YAML for the recall of `internal/research`. The package makes no LLM call.

## Design

- **The history is the dossier corpus.** `Recoveries` reads `dossier.Dossier` values only. `WriteShadow` loads them with `dossier.ReadDir` from `knowledge-base/cycles/` and `.evolve/dossiers-pending/`, for the cycles `N-HistoryWindow` to `N`. It reads the dossier of the current cycle first. It reads the history only for a PASS dossier with `tasks`, so a FAIL closeout reads one file.
- **A ship resets the count.** A ship is a PASS dossier with a `commit_sha` (`shipped`). `failuresSinceLastPass` walks the dossiers in cycle order. A ship of the item clears the list, so an item that shipped and failed again starts a new count. `MinFailures` (2) failures make a recovery.
  - A PASS with no commit and a WARN are neither a failure nor a reset.
  - A cycle that is in both directories counts once.
- **Pure render, one writer.** `RenderRecovery`, `RenderJudgmentLesson`, `recoveryLessonYAML` and `judgmentLessonYAML` are pure. `WriteShadow` is the only function that touches the disk.
- **Agent text is data.** `quote` puts a value in a code span and replaces each backtick with `'`. It joins the lines. `cell` also cuts a value to 240 runes (the dossier keeps about 200 for each reason) and escapes `|` for a table cell. The host text passes `evolve docs ste-lint --strict`, which the tests check with `stelint.Check`.
- **No error path in the YAML.** `lessonEntry.yaml` quotes each value with `strconv.Quote`. A Go double-quoted string is a valid YAML scalar.
- **Errors do not stop the other writes.** `WriteShadow` joins each error, returns each path that it wrote, and creates the directory only when it has a pair to write. An empty workspace path is an error. A corrupt or unreadable dossier of the current cycle is an error. A corrupt history dossier is skipped with no report, as in `dossier.ReadDir`.
- **Create-only.** `WriteShadow` never writes to a path that exists, so it never follows a link that an agent put in the workspace. The check and the write are two steps, which is safe for the one writer of a workspace. Two documents with one base name write one pair, and the error names the collision.
- **The infrastructure mark has one source.** `mark` uses `dossier.PreClassInfraError` and `dossier.PreClassUnknown`, the constants that the classifier of `internal/core` returns.
- **A safe recall digest.** The action of the lesson YAML has no period, so `research.Lesson.Digest` keeps the document name. The pattern holds the slug of the item.
- **The rungs come from the call log.** `laddersAbove` reads `llm-calls.ndjson` of the workspace and keeps each `<phase> <rung>` above `R0`, once. An absent log gives no rung. An unreadable log is an error, and the recovery pair is not written, because its rung line can not be true.

- **Two homes, one writer.** `WriteInto` writes a pair into the directory it receives. `WriteShadow` passes `<workspace>/retrospectives`. At `enforce` the closeout passes `PendingDir` (`.evolve/retrospectives-pending`), so the closeout never touches `docs/retrospectives`.
- **The boundary publishes.** `PublishPending` commits each pair of the pending directory into `docs/retrospectives` with one commit for each pair, and removes the pending copy. A half pair and a link at a pending path stay pending with a WARN line. A pair with a file already in `docs/retrospectives` is dropped from the pending directory and is never replaced (create-only). A commit failure removes the written files, unstages them and leaves the pair pending.

- **The local closeout unit reads the pending pairs through three functions (slice S3d).** `PendingBases` lists each complete pair and warns on a half pair. `LoadPending` returns a `dossier.CloseoutPair` with the subject `retrospective: <base>` and the two files under `DocsHome`. `ClearPending` removes the pending copy. None of them writes in the plane.

## Callers

- `core.cycleRun.writeShadowRetrospectives` (`go/internal/core/retrospective_shadow.go`), from `completeCycle` after the dossier write. It reads `retrospectives.stage` from the policy and writes no document at `off`. At `shadow` it calls `WriteShadow`; at `enforce` it calls `WriteInto` with `PendingDir`. It prints one WARN line on an error.
- `publishPendingRetrospectives` (`go/cmd/evolve/cmd_loop_dossiers.go`), from `publishPendingDossiers` (the boundary after the lanes) and from `publishDossierPairs` (`evolve dossier publish`). It calls `PublishPending` under the dossier publish lock and prints a WARN line on an error.

## Tests

The package has 100% statement coverage and is in `go/.cover-strict` and `go/.apicover-enforce`. The worked example of the spec (`inboxbatch-utf8-and-resolution`, cycles 1804 to 1809) is the main fixture.
