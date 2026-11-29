# Plan: a console review seat from round 2 reads the delta and the open findings

- **Status:** proposed, 2026-11-29; nothing built.
- **Item:** `re-review-rounds-review-the-delta` (console-owned, size L).
- **Extends:** [review-diff-only-audit-rereview-2026-11](review-diff-only-audit-rereview-2026-11.md) and [ADR-0168](../architecture/adr/0168-from-round-2-the-audit-re-reviews-the-repair-diff-and-a-late-finding-is-filed.md). That plan covers the audit phase. This plan covers the review seats that the console runs before a commit.
- **Rules that it applies:** [ADR-0126](../architecture/adr/0126-every-iterative-loop-converges-or-escalates.md) decision 6, [convergence-policy](../architecture/convergence-policy.md) section 4, and [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) for the stage.
- **Package note:** [internal-commitgate](../architecture/packages/internal-commitgate.md).

## 1. Request

The inbox item says: "Each round re-reads the whole diff, so the finding set does not shrink." The no-round-4 rule then forces an escalation or an ad hoc delta review every time.

Its evidence is four console changes of 2026-11-23. A fresh architecture seat found new HIGH findings. The code had passed earlier rounds (#1690 round 4: 4 HIGH; the YAML floor check round 3: 3 HIGH after a round 2 PASS).

Its fix: "Give the review seats a round-aware input: the delta since the last reviewed tree and the prior findings. Classify late findings on already-reviewed lines as items, not blockers."

The item has three acceptance lines. Line 2 says a late finding does not block "unless it is CRITICAL". Line 3 says "a late HIGH does not block". Section 5 (D3) restates both lines, because they conflict with three accepted rules.

**Terms used throughout:**

- **Change:** one console diff under review. The console names it with a label.
- **Round r:** the r-th review pass of one change, by one set of seats.
- **Snapshot:** a git tree object that holds the whole working tree, with new files, at the start of a round.
- **Delta:** the changed line ranges between the snapshot of round r-1 and the snapshot of round r.
- **Open finding:** a finding of an earlier round that no later round marked FIXED.
- **Late finding:** a finding in round 2 or later, with a new host id, at a `path:line` outside the cumulative hunks.
- **Pack:** the input file that the host builds for a seat of round 2 or later.
- **Host id:** `core.HostFindingID`, the id that the host derives from the finding title (`go/internal/core/audit_round_scope.go:52`).

## 2. Facts

**F2.1** The audit phase already has a round-aware re-review. `AuditRoundScope` holds the round, the known host ids, the open previous findings, the cumulative hunks and the hunks of the last fix (`go/internal/core/audit_round_scope.go:32-41`). `auditScopeFor` builds it from the cycle ledger and the cycle workspace (`go/internal/core/audit_rereview.go:44-62`, `go/internal/core/audit_round_scope.go:43-50`).
*Implication:* the idea is built and proven for the audit. The inputs of that code (ledger, cycle, workspace) do not exist for a console change, so the console needs its own store.

**F2.2** The policy table already holds the console rule. `LoopConsoleLane` has `lateFileBar: SeverityHigh` (`go/internal/convergence/rules.go:36-37`). `filedByRule` files a late finding below HIGH, and files a late HIGH or CRITICAL only when its falsification result is `refuted` (`go/internal/convergence/findings.go:72-73`).
*Implication:* the severity rule for console seats is not open. The table states it.

**F2.3** Three accepted texts agree with F2.2. ADR-0126 decision 6 files a late finding below HIGH, and a late CRITICAL or HIGH blocks until a falsification check refutes it. Convergence-policy section 4 binds "the code-review judge and console delta checks" (`docs/architecture/convergence-policy.md:285`), gives later judgments a fixed scope (`:288`), and states the late rule (`:291`). Rule 5 says a dispute goes to the adjudicator, and the operator adjudicates for console lanes.
*Implication:* the item text "a late HIGH does not block" contradicts the policy. A change to that needs an operator decision and an ADR, and this plan does not ask for it (D3).

**F2.4** The commit gate has no round input. `reviewersSatisfied` checks reviewer names only (`go/internal/commitgate/reviewers.go:7-9`).
`CheckReviewRun` binds a seat run to one final tree through `rec.BoundTo(tree)` (`go/internal/commitgate/review_runs.go:56-72`).

The review record holds the attestation and the launch records (`go/internal/commitgate/reviewrecord.go:11-14`).
The gate writes it only after a full pass (`go/internal/commitgate/commitgate.go:284-319`).
*Implication:* a failed round leaves no record. No file names the tree or the findings of the last reviewed round.

**F2.5** The tree-state SHA is a digest: sha256 of `git diff HEAD` (`go/internal/treestate/treestate.go:1-3`, `:15-17`). A digest cannot give a diff between two rounds.
*Implication:* the store must keep a real git object for each round, or the delta cannot be computed.

**F2.6** `evolve agent run` takes its input from `--input` and `--file` (`go/internal/cli/agentcmd/input.go:30-52`), and the console composes that input by hand. The launch record holds the tree before and after the run (`go/internal/cli/agentcmd/run.go:287-291`, `:437-441`) and no hash of the input (`go/internal/launchrecord/launchrecord.go:20-35`). The run keeps the report only when the verdict is FAIL (`go/internal/cli/agentcmd/run.go:219-221`), and keeps 20 at most (`:45`).
*Implication:* there is no seam where "round 3 input is the delta" can be checked. A passing round also loses its report, so the host cannot read its findings later.

**F2.7** The seat verdict comes from the report body. `derivedVerdict` can only fail a report that states PASS and lists a CRITICAL or HIGH finding (`go/internal/cli/agentcmd/verdict.go:36-43`, signal `REVIEW_AGENT_RUN_VERDICT_MISMATCH` at `:20`).
*Implication:* the host already moves a verdict one way, toward FAIL. The new check keeps this property.

**F2.8** The package `commitgate` is a protected surface: `GateGuarantee` at `go/internal/guards/integrity_surface.go:59`. `agentcmd` is not (only its test file at `:323`).
*Implication:* the console builds K3 to K6 and the integration batch merges them. A lane cannot change the package.

**F2.9** Outside practice (accessed 2026-11-29):
- Gerrit keeps each patch set of a change and lets a reader diff any two of them ([concept-patch-sets](https://gerrit-review.googlesource.com/Documentation/concept-patch-sets.html)). A 2009 Eclipse thread asks for "diffs since my last review" and gets no built-in answer ([egit-dev msg00198](https://www.eclipse.org/lists/egit-dev/msg00198.html)).
- A 2025 study that repeats one code-review prompt five times at temperature 0 finds different answers across runs ([Klishevich et al., arXiv:2502.20747](https://arxiv.org/abs/2502.20747)).
- A vendor post says a pipeline must track the blocking findings of each round. It must escalate to a person when the count does not fall ([Contrast Security, "When AI reviewers cannot agree"](https://www.contrastsecurity.com/security-influencers/when-ai-reviewers-cannot-agree)). This is a vendor source, not a study.
*Implication (synthesis):* keep a snapshot per round, diff two snapshots, and measure the count of blocking findings per round. A fresh whole-diff read gives a different finding set each time, so the set cannot shrink by itself.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| A seat of round 2 or later reads the delta and the open findings | fixture: the pack of round 3 equals the delta plus the open findings | 100% |
| A late MEDIUM or LOW does not block | fixtures that block on one | 0 |
| A late HIGH or CRITICAL still blocks | fixtures that let one pass | 0 |
| The host never lifts a verdict | fixtures where FAIL becomes PASS or WARN | 0 |
| Rounds converge | late findings per round from round 3, in the shadow data | falls; measured in section 9 |

Non-goals:

- The plan does not change round 1. Round 1 reads the whole diff.
- The plan does not change the round budget or the ladder. The ladder owns "no round 4".
- The plan does not add a falsification run. Section 10 explains the limit.
- The plan does not change the audit phase.

## 4. Candidate designs

Criteria: **C1** the seat input of round r is the delta plus the open findings, and code enforces this. **C2** the host can read the findings of earlier rounds, also of a passing round. **C3** the severity rule has one home. **C4** the change is small in protected files. **C5** a console that skips the step is caught.

| Design | Idea | C1 | C2 | C3 | C4 | C5 |
|---|---|---|---|---|---|---|
| A. Persona rule | Tell each seat in its persona to read the delta from round 2. | no | no | yes | yes | no |
| B. Round store and pack verb | A change-keyed round store, a verb that builds the pack, a verb that records the report, and a check in the gate. | yes | yes | yes | medium | yes, with `--change` |
| C. `evolve agent run --round` | The generic runner finds the last round and builds the input itself. | yes | yes | no: review policy enters a generic runner | small | no |
| D. Reuse `AuditRoundScope` as is | Build an `AuditRoundScope` for a console change. | yes | no: it reads the cycle ledger | no: two meanings for one type | small | no |
| E. B, plus a rule that lifts a late HIGH | The host drops a late HIGH from the blockers. | yes | yes | no: it breaks F2.2 and F2.3 | medium | yes |

**Why B wins.** It is the only design that stores the snapshot and the findings (C2) and that makes the input checkable (C1, C5). The cost is a new store and two verbs, in a protected package.

**Why not A.** The item shows that a prompt rule does not hold. The whole-diff read happens by default. A seat can ignore a rule, so the set does not shrink (F2.9, synthesis).

**Why not C.** `evolve agent run` serves every profile, also builders and the cycle. Review policy does not belong there. Only two small edits go there (K4, K5).

**Why not D.** The type reads the ledger, the cycle and the workspace (F2.1). A console change has none of them. Section 5 D5 reuses the pure parts instead.

**Why not E.** F2.2 and F2.3 forbid it, and no falsification run exists to justify it.

## 5. Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D1 | Round 1 reads the whole diff. From round 2, the host builds a pack. The pack holds the delta since the last snapshot, the cumulative hunks and the open findings with their host ids. | F2.1, F2.9 | a whole-diff read in each round |
| D2 | The host stores each round of a change in a file, `<git common dir>/evolve/reviews/rounds/<change>.json`, next to the review records (`go/internal/commitgate/reviewstore.go:11-21`). A round holds the snapshot tree id, the tree-state SHA, the pack hash, the run ids and the findings with their dispositions. A ref `refs/evolve/review-rounds/<change>/r<n>` keeps each snapshot object alive. | F2.4, F2.5 | `ReviewRecord`: it is keyed by the final tree and written only on a pass |
| D2b | The snapshot is a tree object that the host writes with a temporary index (`git add -A`, then `git write-tree`). A new file counts. The delta is `git diff-tree -r -p -U0` between two snapshots. Hunks use the post-image side. | F2.5, [plan 0168](review-diff-only-audit-rereview-2026-11.md) D2c | `git diff HEAD` text: it misses an untracked file and it is not stable |
| D3 | The severity rule is the table rule: a late MEDIUM or LOW is filed and does not block. A late HIGH or CRITICAL blocks until a falsification result refutes it. A dispute goes to the operator as adjudicator. The item acceptance lines 2 and 3 are restated to match (section 8, T3). | F2.2, F2.3 | the item text "a late HIGH does not block": it conflicts with ADR-0126 decision 6 and ADR-0168 decision 5, and it needs an ADR and an operator decision |
| D4 | The host never lifts a verdict. A late entry that fails the host check forces FAIL. No input turns a FAIL into PASS or WARN. | F2.7 | a lift rule (design E) |
| D5 | A new small type, `commitgate.ReviewRound`, holds the known host ids, the open previous locations and the cumulative hunks. The late test is one shared function in the leaf package `convergence`, and the audit calls it too. `parsePostImageHunks` moves to `convergence` for the same reason. | F2.1, F2.8 | `AuditRoundScope` (design D); a copy of the late test in `commitgate` |
| D6 | Identity is the host id. A new id at the location of an open previous finding is not late, and the old finding stays open. A previous id with no disposition stays open. | [plan 0168](review-diff-only-audit-rereview-2026-11.md) D4 | title match; one key for each loop |
| D7 | The launch record gets a field `input_sha256`. The record verb refuses a run of round 2 or later whose input hash is not the pack hash. | F2.6 | trust the console to pass the pack |
| D8 | `agentcmd` keeps the report of each review run that writes no source, not only a FAIL. The record verb copies the findings into the round store, so the keep limit of 20 does not lose them. | F2.6 | keep nothing: the next round has no findings to read |
| D9 | Enforcement is a stage key, `workflow.convergence.review_rereview.stage` (proposed name), default `shadow` ([ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md)). At `shadow` the host builds the snapshots and emits the signal `REVIEW_REREVIEW_SHADOW`, and the seat input does not change. At `enforce`, the pack is the input and the gate checks it. | F2.4 | the key `workflow.convergence.stage`: a flip also flips the Stop of every loop |
| D10 | The gate verb `evolve commit-gate run` gets an optional flag `--change <label>`. At `enforce`, when the change has a recorded round, each `run:` token must name a run of the latest round. | F2.4 | no flag: the gate cannot tell that a change is in round 3 |

**Worked example (synthetic, from the shape of the item).** Round 1 records snapshot S1 and finds H1 (HIGH, `go/a/x.go:40`) and M1 (MEDIUM, `go/a/y.go:12`). The builder fixes H1 and edits `x.go` lines 38-45.

Round 2 builds snapshot S2. The delta is `x.go:38-45`. The pack lists M1 as open and H1 as "verify FIXED".

The seat reports a MEDIUM at `go/a/z.go:7`. That file is outside the hunks and the id is new, so the finding is late.
It goes under `## Filed (late)` and becomes one inbox item. It does not block.
A HIGH on the same line blocks, and the dispute goes to the operator.

## 6. Components

| Id | Component | Home (proposed) | Red tests |
|---|---|---|---|
| K1 | Round store: read and write the round file, atomic write, ref per snapshot, a loud error on a corrupt file. | new `go/internal/commitgate/roundstore.go` | T2, T13 |
| K2 | Snapshot and delta: temporary index, `write-tree`, `diff-tree -U0`, post-image hunks. | new `go/internal/commitgate/roundsnapshot.go` | T1, T2 |
| K3 | `ReviewRound` and the pack builder: delta, cumulative hunks, open findings, the filing rule text. | new `go/internal/commitgate/roundpack.go` | T1, T4 |
| K4 | `input_sha256` in the launch record, set from `r.input`. | `go/internal/launchrecord/launchrecord.go`, `go/internal/cli/agentcmd/run.go:437` | T8 |
| K5 | Keep the report of each non-writer run. | `go/internal/cli/agentcmd/run.go:219` | T7 |
| K6 | The verbs `commit-gate round pack --change L` and `commit-gate round record --change L --run ID`, and the one-way check of the late entries. | new `go/internal/commitgate/roundcmd.go`, `go/internal/cli/guardcmd` | T3, T5, T11 |
| K7 | Shared late test and `PostImageHunks` in the leaf package. The audit calls them. | `go/internal/convergence/`, `go/internal/core/audit_round_scope.go` | T9, T10 |
| K8 | Gate check with `--change` at enforce. | `go/internal/commitgate/review_runs.go` | T6 |
| K9 | Stage key, signal `REVIEW_REREVIEW_SHADOW` with `would_file` and `would_block`, and the `StageActor` entry. | `go/internal/policy/convergence.go`, `go/internal/gateregistry/`, `commitgate` | T12 |
| K10 | Docs: one paragraph in convergence-policy section 4 and section 11, the package notes `internal-commitgate` and `internal-cli-agentcmd`, and `signal-codes.md` (run `evolve signals codes generate`). | `docs/` | T14 |

The builder must read each module and list its real exports before it calls them. Each code name above is a proposal. The code index can lag `origin/main`, so refresh it first. The console builds K1 to K3, K6 to K9, because `commitgate` and `gateregistry` are protected.

## 7. Order

1. K7: move the shared parts. The audit tests stay green. This step has no live effect.
2. K1, K2 and K3: the store, the snapshot and the pack. Pure functions over a temporary git repository.
3. K4 and K5: the two small `agentcmd` edits.
4. K6 and K9: the verbs and the shadow stage. The seat input does not change.
5. K8: the gate check, active only at `enforce`.
6. K10: the docs, in the same change as K8.

## 8. Tests (red first)

| Test | Package | What it proves | Item acceptance |
|---|---|---|---|
| T1 `TestRoundThreeInputIsDeltaPlusOpenFindings` | `commitgate` | A fixture change goes through three rounds. The pack of round 3 holds only the hunks since snapshot 2, the cumulative hunks, and the open findings of rounds 1 and 2. A finding that round 2 marked FIXED is not open. | 1 |
| T2 `TestSnapshotHoldsUntrackedFile` | `commitgate` | A file that the builder adds in round 2 appears in the delta. | 1 |
| T3 `TestLateMediumFiledLateHighBlocks` | `commitgate` | In round 3, a MEDIUM at an unreviewed location is filed and does not block. A HIGH at the same location blocks. A CRITICAL blocks. Restated criteria 2 and 3: "a late MEDIUM or LOW does not block, and a late HIGH or CRITICAL blocks until refuted". | 2, 3 |
| T4 `TestRewordedOpenFindingIsNotLate` | `commitgate` | A new id at the location of an open finding is not late, and the old finding stays open. | 2 |
| T5 `TestRecordRefusesRunNotBoundToPack` | `commitgate` | A run of round 3 whose `input_sha256` differs from the pack hash is refused. | 1 |
| T6 `TestGateRefusesRunOutsideLatestRound` | `commitgate` | With `--change` at `enforce`, a run of round 1 does not satisfy a change in round 3. At `shadow` the same input passes. | 1 |
| T7 `TestKeepsReportOfPassingReview` | `agentcmd` | A PASS review run keeps its report. A writer run keeps none. | 1 |
| T8 `TestLaunchRecordHoldsInputHash` | `agentcmd` | The record holds sha256 of the exact input. | 1 |
| T9 `TestAuditScopeUnchangedAfterMove` | `core` | The audit scope tests still pass after K7. This guard passes today. | none |
| T10 `TestLatePredicateOneHome` | `convergence` | The audit and the console call one function, and it files a late MEDIUM and blocks a late HIGH for `LoopConsoleLane` and `LoopAuditRepair`. | 2, 3 |
| T11 `TestOneWayCheckNeverLifts` | `commitgate` | A table of 8 FAIL reports stays FAIL. A late entry with a known id, a location inside the hunks, or a HIGH forces FAIL. | 3 |
| T12 `TestShadowKeepsInputAndEmitsSignal` and `TestStageActorAtEnforce` | `commitgate`, `policy` | At `shadow` the seat input equals today's input, and the signal carries `would_file` and `would_block`. At `enforce` a spy `StageActor` acts through the production entry point (ADR-0167, rule S3). | 1 |
| T13 `TestCorruptRoundFileFailsLoud` | `commitgate` | A corrupt file gives exit 2 and a message that names the file. It never gives round 1 silently. | none |
| T14 docs check | `docs` | Convergence-policy section 4 names the console seats, and each link resolves. | none |

T9 is a regression guard. The other tests are red before the build. The builder must grep that each named test exists before it reports the build done.

**Acceptance for the build**
- T1 to T8, T10 to T13 pass with `go test -count=1` on Linux and macOS, with Go 1.23.
- `evolve docs ste-lint --strict` has 0 findings on the K10 files.
- The whole-tree ratchets and `apicover` pass, because the change adds exported names.
- A replay of the shape of #1690 gives a fixture with 4 findings in code that round 1 passed. The pack of round 3 is the delta. The late MEDIUM and LOW findings are filed.

## 9. Rollout

- **Stage:** `workflow.convergence.review_rereview.stage`, default `shadow`, with its own signal and scorer (ADR-0167).
- **Shadow:** the console runs `round pack` and `round record` for each change. The seat input stays the whole diff. Each record gives the late counts by severity, the delta size, and `would_file` and `would_block`.
- **Flip rule:** flip with `evolve stage verify <key>` after 2 shadow waves on an intact chain, when K8 and T12 pass. The core `StageActor` port of ADR-0167 S3 must exist first (open item `shadow-contract-k1b-stage-actor-ports`, as plan 0168 section 9 records).
- **Measure:** the count of late findings per round, and the count of blocking findings per round, for each change. A change whose blocking count does not fall from round 2 to round 3 goes to the operator, which matches the practice in F2.9.
- **What changes our mind:** if late HIGH findings cause most blocks from round 3 on, the delta alone does not make reviews converge. Then build the falsification run (section 10) before the flip.

## 10. Limits and risks

| Risk or limit | Control |
|---|---|
| A late HIGH on old code still blocks. Of the four cases in the item, a fresh seat found HIGH findings in two. This plan shrinks the MEDIUM and LOW noise and fixes the scope, but it does not remove a real HIGH. | By design (D3). The operator adjudicates a dispute. A falsification run is the follow-up: a fresh read of the cited location, with its own persona and routing row. |
| The console skips the pack. | At `enforce`, the gate with `--change` refuses (D10). A change that never passes `--change` is not caught. Open question Q2. |
| The hunks are wrong after a rebase. | The snapshot is a tree object, not a branch name. A rebase widens the delta, which is safe, and T2 covers a moved base. |
| The snapshot objects grow the repository. | One tree per round. The refs go away with `evolve gc` of merged changes (open question Q3). |
| The auditor-style reword hides an old finding. | D6 and T4. |
| The change touches a protected package. | The console builds it. |
| A test cannot prove that a seat obeys the pack. | The one-way check (D4) and the input hash (D7) bound the damage. The seat can still miss a defect that the delta hides. |

## 11. Open questions

- **Q1 (answered, D3):** the severity rule. The table rule stands. The item text is restated.
- **Q2:** must `record-pr` require `--change` at `enforce`, so that no attestation skips the round check? Recommendation: yes, at the same flip.
- **Q3:** which verb removes the refs of a merged change? Recommendation: the existing branch gc, with a test. The builder lists the exports first.
- **Q4:** the hand-off after `round record` for a filed late finding. Reuse the inbox writer that plan 0168 Q2 names, and the builder picks the one that deduplicates.
