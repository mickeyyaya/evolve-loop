# The release rollback gets its own ship class

> Status: design, 2026-11-29. Not built. Inbox item: `release-rollback-revert-cannot-pass-the-commit-gate`. Related: [publishing-releases.md](../guides/publishing-releases.md), [internal-rollback.md](../architecture/packages/internal-rollback.md), [internal-phases-ship.md](../architecture/packages/internal-phases-ship.md). The plan [shadow-contract-k5-stage-flip-2026-11.md](shadow-contract-k5-stage-flip-2026-11.md) (D9) uses the same pattern: a typed ship class with its own verifier.

## 1. The problem

The item says: "the release rollback ships its revert with no commit-gate attestation, so the revert probably stays local". The reviewer read the code and did not run it. This plan re-reads the code on `origin/main` and finds that the item is true, and that it understates the defect.

### Terms used throughout

| Term | Meaning |
|---|---|
| Ship class | The value of `evolve ship --class`. It selects the checks that run before a commit. |
| Attestation | The file `.commit-gate/attestation.json`. A review run wrote it for one staged tree. |
| Journal | The file that the release pipeline writes at each publish. It holds `version`, `tag`, `commit_sha` and `branch`. |
| Rollback | `evolve rollback`. It deletes the release and the tag, and it reverts the release commit. |

### Findings

**F1.1** `revertAndShipWith` runs `git revert --no-edit <sha>` and then `evolve ship --class manual --auto-confirm=<reason> <msg>` (`go/internal/rollback/rollback.go:353-366`). `git revert` without `--no-commit` creates the revert commit at once ([git-revert manual](https://git-scm.com/docs/git-revert/2.37.0), read 2026-11-29).
*Implication:* when ship starts, the working tree is clean and the revert is already a local commit.

**F1.2** The manual class stages with `git add -A`, then tests `git diff --cached --quiet`. Exit 0 logs "no staged changes; nothing to ship" and returns `errEmptyDiff` (`go/internal/phases/ship/verify.go:178-185`, `:235`). `verifyAndLand` turns that error into `ExitOK` (`go/internal/phases/ship/native.go:295-297`).
*Implication:* with a clean tree, ship exits 0 and pushes nothing. This check runs before `verifyCommitGateAttestation`.

*Run, 2026-11-29:* the evidence build of `evolve` ran in a scratch repo with a bare origin, a pushed release commit and `git revert --no-edit`.

- With an ignored `.evolve/`, `ship --class manual --auto-confirm=...` printed "no staged changes; nothing to ship".
- It exited 0, and `main` stayed ahead of `origin/main` by 1.
- With `.evolve/` not ignored, ship staged its own state files and failed with `COMMIT_GATE_MISSING`.

**F1.3** `revertAndShipWith` returns `reverted` when the ship child exits 0 (`rollback.go:362-366`). The overall result then counts as success (`internal-rollback.md:14`).
*Implication:* the rollback can report success while the bad release stays on `origin`. The item expected `PARTIAL (local-only)`. The code path above gives a false success. This is worse, because no one looks for it.

**F1.4** If the tree is dirty, the next gate refuses. `verifyClass` for `manual` calls `verifyCommitGateAttestation` (`verify.go:151-157`). It returns `CodeCommitGateMissing` when the attestation file does not exist (`go/internal/phases/ship/commitgate.go:55-64`). Only `--bypass-commit-gate` skips it (`commitgate.go:50-53`).
*Implication:* the item is right about the second failure. Two gates stop the revert, and a fix for one leaves the other.

**F1.5** The tests that exist never drive the real ship. They use a fake `evolve` script and a fake git (`go/internal/rollback/rollback_unit_test.go:104-173`).
*Implication:* no test catches F1.2 or F1.4. The item asks for a red test through the real path.

**F1.6** `--push-only` cannot rescue a local revert. It refuses ahead commits that are not in the ship journal (`go/internal/phases/ship/pushonly.go:85-94`).
*Implication:* the revert needs ship provenance, and only a full ship run gives it.

**F1.7** `ClassRelease` is the other pipeline-internal class. It verifies nothing and stages a fixed release file set (`verify.go:144-150`, `go/internal/phases/ship/gitops.go:200-202`).
*Implication:* a revert touches other files, and a class that trusts the caller is not a good base for a revert.

**F1.8** `publishing-releases.md:288` states that rollback ships with `--class manual --auto-confirm=<reason>`. The commit gate stays on for every manual ship, and the guide says the pipeline never uses a bypass (`:287`).
*Implication:* the guide describes the current code and it must change with the fix.

## 2. The approaches

Scores are 1 to 5. A higher score is better. Each total is the sum of the five scores.

| Approach | Reaches origin | Manual gate stays whole | Checks the revert content | Audit record | Small change | Total |
|---|---|---|---|---|---|---|
| A. The pipeline writes an attestation for its own revert | 5 | 3 | 1 | 3 | 4 | 16 |
| B. `--bypass-commit-gate` in the rollback | 5 | 2 | 1 | 2 | 5 | 15 |
| C. A new ship class `rollback` with its own verifier | 5 | 5 | 5 | 5 | 2 | 22 |
| D. `--class release` for the revert | 5 | 5 | 1 | 2 | 4 | 17 |
| E. A recorded-reason exception inside the manual class | 5 | 3 | 2 | 4 | 3 | 17 |
| F. Keep the local commit and run `ship --push-only` | 1 | 5 | 1 | 1 | 4 | 12 |

- A writes a review record that no review made. The tree SHA matches, so the check passes, but the claim "a reviewer ran" is false. It also needs a dirty tree, so it still needs F1.2 fixed.
- B skips the gate and the persona lint, and it only logs the skip. The item and the guide (`publishing-releases.md:287`) forbid it as a routine.
- D has no check that the staged change is a revert.
- E puts a hole in the one class that the gate protects. Each later author can use the hole.
- F fails by F1.6.
- C costs the most code. It is the only option that proves the staged change is the inverse of the journaled release. The other options trust the claim of the pipeline. Its cost is one class, one verifier file and one flag.

**D1. Build approach C.** Reasons: F1.4 and F1.7 rule out reuse of the existing classes, and F1.2 needs a change in the rollback in every approach. Rejected: A, B, D, E and F, for the reasons above.

**What changes this decision.** If a second pipeline needs an internal revert, generalize the class to `revert` with a named source record. Do this only when a second user exists.

## 3. The design

The class is `rollback`. It has three parts.

### 3.1 The rollback stops committing before ship (fixes F1.1 to F1.3)

D2. `revertAndShipWith` runs `git revert --no-commit <sha>`. The change is staged and no commit exists. Ship makes the commit. Because: ship then owns the commit, the push and the ship journal entry, so F1.6 holds.

D3. The rollback runs `evolve ship --class rollback --rollback-journal <journal path> <msg>` with `cmd.Dir` set to `repoRoot`. The current call sets no directory (`rollback.go:362`). Because: a child that inherits the working directory of the caller can act on the wrong repository.

D4. After ship exits 0, the rollback reads the relation of `HEAD` to `origin/<branch>` (`gitexec.Git.RelationToRemote`, `go/internal/gitexec/relation.go:28`). It reports `reverted` only when `HEAD` is on the remote. Otherwise it reports `local-only`. Because: a child exit code is not proof of a push. F1.3 shows a clean exit with no push.

### 3.2 The class and its verifier (fixes F1.4)

D5. `ClassRollback = "rollback"` joins the constants and `IsValid` (`native.go:30-44`), and the error text at `native.go:186`. `verifyClass` gets one case that calls `verifyRollbackDiff`, in a new file `go/internal/phases/ship/rollbackclass.go`. It does not call `verifyCommitGateAttestation`, and `reviewTrailer` stays manual-only (`commitgate.go:17`). Because: the gate checks for a human review. A machine revert has no review, and a recomputed proof is stronger.

The verifier recomputes each rule from git and the journal. It does not trust the record.

| Rule | Check | Refusal |
|---|---|---|
| V1 | `--rollback-journal` names a readable journal with a non-empty `commit_sha`. | `CodeArgs`, class config |
| V2 | The journal `commit_sha` is an ancestor of `HEAD`. | The release is not on this branch. |
| V3 | The staged path set equals the path set of `git diff-tree <sha>^ <sha>`. | An extra or a missing path. |
| V4 | For each staged path, the staged blob equals the blob at `<sha>^`, or the path is absent at `<sha>^` and is staged as deleted. | Content that is not the inverse. |
| V5 | The staged set is not empty. | An error, never `errEmptyDiff`. A clean tree means that the revert did not run. |

*Implication of V4:* if a later commit changed one of the files, `git revert --no-commit` conflicts, or the blob differs, and the class refuses. A rollback after a later change is not an automatic rollback. The operator reverts by hand through the manual class.

D6. `res.Provenance` is `rollback (journal-verified: v<version>)`. The ship journal and the rollback ledger (`.evolve/release-rollbacks.jsonl`, `LedgerEntry` at `rollback.go:71`) record the class and the journal path. Because: the item asks that "the rollback provenance is recorded in the ledger".

D7. The class skips `runPersonaLint`, as the release class does. A revert restores a state that already passed lint. Because: the lint reads `agents/` and the profile directory, and a revert to a green release cannot add a new persona fault. This is an assumption. If review disagrees, add the lint call; it costs one line.

### 3.3 What stays as it is

- The manual class is unchanged: the empty-diff clean exit, the attestation and the bypass flag. The clean exit for a manual ship with nothing staged is correct for a person.
- The commit-prefix gate runs for the new class. Its manifest can refuse a `revert:` prefix. If `.evolve/commit-prefix-scope.json` exists and refuses it, the builder adds the prefix to the manifest, and does not skip the gate. `Bypass` allows only the manual class (`go/internal/commitprefixgate/commitprefixgate.go:111-122`).

### Worked example

The journal says `version 1.0.0`, `commit_sha abc123`. The release commit changed `plugin.json` and `CHANGELOG.md`. The publish fails at the marketplace poll.

1. The rollback deletes the release and the tag.
2. `git revert --no-commit abc123` stages the two files at their `abc123^` content.
3. `evolve ship --class rollback --rollback-journal <path> "revert: bad build [rollback of v1.0.0]"` checks V1 to V5, commits and pushes.
4. The rollback sees `HEAD` on `origin/main` and reports `reverted`. The ledger line carries `class: rollback`.

If step 2 had left a clean tree, V5 refuses and the rollback reports `failed`.

## 4. Components, red tests and acceptance

Red first means: the test fails on `origin/main` for the stated reason. Name each test in the PR so a reviewer can grep that it exists.

| Id | Component | Red test | Acceptance |
|---|---|---|---|
| C1 | A real-ship rollback test in `go/internal/rollback` with a bare remote and real git. It runs the real `ship.Run`, not a fake script. | `TestRollback_RevertReachesOriginThroughRealShip`: seed a release commit, run the rollback, assert `origin/main` holds the revert. Red now: F1.2 gives exit 0 and no push. | Green after C2 and C3. The test fails if C3 is reverted. |
| C2 | `revertAndShipWith`: `--no-commit`, `--class rollback`, `--rollback-journal`, `cmd.Dir`, and the D4 postcondition. | `TestRevertAndShipWith_ExitZeroButNotOnRemote_LocalOnly`: a ship child that exits 0 with no push gives `local-only`. Red now: gives `reverted`. | The existing unit tests stay green after their fake-script args change. |
| C3 | `ClassRollback` and `verifyRollbackDiff` (V1 to V5). | One test for each rule that refuses: `TestRollbackClass_Refuses{NoJournal,NotAncestor,ExtraPath,WrongContent,EmptyStage}`, and `TestRollbackClass_AcceptsExactInverse`. | Each refusal returns a typed ship error. No test sets `BypassCommitGate`. |
| C4 | The gate stays on for the manual class. | `TestManualClass_StillRequiresAttestation`: a staged revert under `--class manual` with no attestation returns `CodeCommitGateMissing`. | Green before and after. It guards against a fix that weakens the manual class. |
| C5 | Audit record. | `TestRollback_LedgerAndShipJournalRecordClass`: both files name the class `rollback` and the journal path. | Matches D6. |
| C6 | Docs. | The consistency check of the docs review. | `publishing-releases.md:288` and `internal-rollback.md:17` describe the new call. `internal-phases-ship.md` lists the fifth class. The error text at `native.go:186` lists it. |

Order: C1 and C4 first (red and guard), then C3, then C2, then C5 and C6. One builder seat, one worktree.

## 5. Limits and open questions

- The verifier checks content at the git level. It does not check that the journal is the one that the pipeline wrote. A person who can write the journal and stage a revert can use the class. That person can already run `git push` with no ship. The class does not widen what that person can do.
- A test with real git proves the push to a bare remote. It does not prove the behavior of the GitHub branch protection on `main`. The rollback still fails there, and it reports `local-only`.
- Q1: is an ADR needed? A ship class is cheap to remove, so this plan says no. If the operator wants the class set frozen, write one.
- Q2: D7 (skip the persona lint) is an assumption.

## 6. Sources

- git-revert manual, `--no-commit`: <https://git-scm.com/docs/git-revert/2.37.0>, read 2026-11-29.
- SLSA: provenance says where an artifact came from. It does not prove that a review happened. Valid provenance can cover malicious code that ran inside the legitimate pipeline: <https://slsa.dev/blog/2022/06/slsa-github-workflows> and <https://slsa.dev/spec/v1.2/distributing-provenance>, read 2026-11-29. Synthesis: approach A is a record with no review behind it, so it scores 1 on checking the content.
- anodizer rollback, an automated release tool whose default rollback is `git revert --no-edit <sha>` to keep history: <https://docs.rs/crate/anodizer/0.8.0/source/src/commands/tag/rollback.rs>, read 2026-11-29. One data point; it shows no provenance step.
- AWS Well-Architected OPS06-BP01, plan for unsuccessful changes, a rollback must be deterministic: <https://docs.aws.amazon.com/wellarchitected/latest/operational-excellence-pillar/ops_mit_deploy_risks_plan_for_unsucessful_changes.html>, read 2026-11-29.
