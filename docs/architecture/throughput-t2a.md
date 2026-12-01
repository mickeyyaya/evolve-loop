# Throughput T2a: one verify for a byte-identical rebase

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T2a (§6.1, §6.2), order §7, verification §8. Research: `docs/research/pipeline-throughput-10x-2026-11.md`, findings F2.1 to F2.3 and requirement R2. Both files are in PR #1967 and are not on `main` yet. ADR: none, because the plan asks for an ADR only for T2b.
>
> This file is the spec of record for T2a. The rules for each stage key are in [the shadow-stage contract](shadow-stage-contract.md). This file does not repeat them. The local floor of ADR-0177 (`docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`, proposed, not on `main`) is the late check that the flip needs (§7.4 condition 6). GitHub CI is not evidence in this design. Each slice lands through the local landing of ADR-0177, with no PR and no push (§10).
>
> **Status:** proposed, 2026-12-01. Revision 2 of the same day answers the independent review. It adds the scope rule (D17), a leaf decider with no import cycle (D18) and the promotion data in the seed (D19). It also adds a strict `caught` rule (D15) and the enforce port (D20). **Item:** `throughput-t2a-identical-rebase-skip-recheck`.
>
> **Revision 3** answers the second review. Slice 1 now holds the promotion data, the ratchet row and the scorer (§10.1). The stage and the actor reach core only through protected wiring (D21). The flip waits for the local floor at each boundary (D22).

**Terms used throughout:**

- **Identity carry:** the recovery step that carries the audit verdict across a rebase when the change is byte-identical (`identityCarryForward`, ADR-0105 B3).
- **Composed tree:** the tree of the lane worktree after the rebase. It is the new `main` plus the change.
- **Composed re-check:** the four gates `compile`, `test`, `acs` and `apicover` on the composed tree.
- **Scan:** the repo-contract test run of the ship before the push. It has the pack, the by-name tests, the added-test backstop and the importer backstop.
- **Text proof:** the identity proof of today. The binary diff text of the change is equal on the old base and on the new base.
- **Tree proof:** the identity proof of this design. The composed tree equals the new `main` plus the audited blobs, by tree id.
- **Scope rule:** the check that the scan tests each change path at least as widely as the `test` gate does (D17).
- **Held decision:** a red decision that waits in the cycle for the event that resolves it (§5.6).
- **Lease:** the ship-window lease.
- **Escape:** a skip decision whose composed tree had a red that no later event resolved (§5.6).

Ids F3.n and D<n> belong to this file. An id from the plan or the research has the word "plan" or "research" before it.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [Findings](#3-findings)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Worked example: cycle 2702](#6-worked-example-cycle-2702)
7. [Shadow measurement and the enforce bar](#7-shadow-measurement-and-the-enforce-bar)
8. [Rollback](#8-rollback)
9. [Acceptance tests, red first](#9-acceptance-tests-red-first)
10. [Build slices](#10-build-slices)
11. [Guards](#11-guards)
12. [Limits](#12-limits)
13. [Open questions](#13-open-questions)

## 1. Request

The operator asked: "Did we full speed working on 10x latency improvement". The operator approved the plan on 2026-11-30.

The plan states T2a in one line: "A lane that rebases to the same tree lands with no composed re-check and one scan." Research F2.3 gives the reason: "A byte-identical rebase in cycle 2702 still cost a 19.3-minute re-check and a second scan of 12.7 minutes."

The component note adds two rules. `go/internal/core/ship_recovery.go` is protected, and rebase recovery must route through Build. The proof of byte identity must use the tree hash, not a diff of text.

## 2. Goals

| Goal | Measure | Target |
|---|---|---|
| G1. No red tree lands because of a skip | escapes in the shadow; reds on `main` that attribution assigns to a skip | 0 |
| G2. The protected rule holds | the route of a rebase that is not byte-identical | Build or Audit, as today |
| G3. One verify for a byte-identical rebase | composed re-checks for each identity carry that passes the scope rule, at `enforce` | 0, from 1 today |
| G4. A shorter lease hold | before the flip, the sum of `recheck_ms` over the skip decisions; after the flip, the lease-hold signal of T0 (§7.5) | less by the re-check time, for example 19.3 minutes in cycle 2702 |

The order is G1, G2, G3, G4. A gain in time never pays for a red `main`.

## 3. Findings

**F3.1** In wave 194 (cycles 2687 to 2721), the identity carry ran the composed re-check 17 times. 13 runs were green. 4 runs were red.

| Source | Count | Detail |
|---|---|---|
| `.evolve/ledger.jsonl`, kind `composition-verdict` | 13 | each has the method `identical-rebase` and `pass` for each of the four gates |
| signal `ORCHESTRATOR_COMPOSED_GATE_DECLINED`, origin `Orchestrator.identityCarryForward` | 4 | cycle 2688 seq 350, cycle 2707 seq 284, cycle 2707 seq 488, cycle 2710 seq 650 |
| `.evolve/scoped-recheck-shadow.ndjson` | 17 | one record for each composed re-check |

Source: `jq` queries of the three files and of `.evolve/runs/cycle-N/signals.ndjson`, run on 2026-12-01.
*Implication:* the plan and the item count 13 re-checks. The real sample is 17, and the 4 red runs carry the information about risk.

**F3.2** The ledger writer refuses a `composition-verdict` record unless each required gate is `pass` (`go/internal/adapters/ledger/composition.go:223-225`). A red re-check therefore writes no ledger record.
*Implication:* a replay of the ledger kind alone sees only the green runs. It cannot measure the risk of a skip.

**F3.3** The time budget of wave 194 has 13 timed re-check spans with 481 minutes in total (8.02 h, or 7.4% of the 107.76 lane-hours). The log lines that bound each span have no timestamp, so each span has an error of up to 17 minutes. The composed gate runner records no time for each gate.
Source: `.evolve/evidence/throughput/internal_time_budget.md` Q1 method and Q2 table (the evidence of the research); `go/cmd/evolve/cmd_composition_wiring.go:134-152`.
*Implication:* the gain is real, but its measure is coarse. The shadow must record the time of each gate.

**F3.4** The recovery takes the lease before the rebase (`ship_recovery.go:45`), so the re-check runs inside the lease. It keeps the lease when the next phase is Ship, and the ship phase runs inside it (`go/internal/core/shipwindow_hold.go:76-89`). The lease breaks at its hard cap of 60 minutes (`go/internal/shipwindow/heartbeat.go:13`, `:73-77`). Cycle 2707 had a 50-minute re-check and 24 to 28 minute scans, and it lost the lease three times (research F2.3).
*Implication:* each minute of re-check is a minute in which no other lane can land.

**F3.5** The re-check runs four gates (`cmd_composition_wiring.go:50-70`, `:105-118`; `go/Makefile` lines below):

| Gate | `make` target | Scope | Flags |
|---|---|---|---|
| `compile` | `build` (`go/Makefile:64-66`) | `./cmd/evolve` | none |
| `test` | `test` (`go/Makefile:111-116`) | the importer closure of the change against `main` (`go/internal/changedpkgs/gatescope.go:16-37`) | `-race -count=1 -cover`, and the treewalk guard |
| `acs` | `test-acs-durable` (`go/Makefile:238-239`) | `./acs/regression/...` | `-tags acs` |
| `apicover` | `apicover-enforce` (`go/Makefile:285-295`) | the enforced packages in the closure | `-tags integration`, coverage, then `apicover-check` |

**F3.6** The scan runs on the same composed tree. It runs the pack and the by-name tests, then the added-test backstop, then the importer backstop (`go/internal/phases/ship/repocontract.go:469-486`). Each run is `go test -json -count=1 -timeout` (`repocontract.go:169-175`). The scan and the `test` gate select packages in different ways:

| Change path | The `test` gate tests | The scan tests |
|---|---|---|
| a `.go` file of package X, outside `testdata` | the importer closure of X (`gatescope.go:22-36`) | the same closure less the pack (`repocontract_importers.go:35-52`) |
| a file under `go/` that is not `.go`, for example the testdata of X | the closure of X: `PatternOf` keeps the package before `testdata` (`go/internal/changedpkgs/pathpattern.go:18-27`) | the curated by-name list only (`go/internal/repocontract/datafiles.go:31-34`). `FileToPackage` keeps only `.go` files (`changedpkgs.go:13-17`). A tree with no Go change skips the backstop (`repocontract_importers.go:35-38`). |
| `go.mod`, `go.sum`, `go/vendor/`, a file directly in `go/` | the full suite `./...` (`pathpattern.go:15-16`, `:29-31`; `gatescope.go:27-28`). The one exception is `go/.apicover-enforce`, which the `test` gate skips (`gatescope.go:24`) and the `apicover` gate reads. | the same as the row above |
| a `.go` file under `testdata` | the closure of the package before `testdata` | the pattern of the testdata directory (`changedpkgs.go:25`), which holds no package |
| a path outside `go/`, for example a document | none: `PatternOf` refuses it (`pathpattern.go:11-13`) | the curated by-name list (`datafiles.go:31-34`) |
| a changed test under `go/acs/regression/` | the `acs` gate, with `-tags acs` | none: an added test only, with its tags (`repocontract.go:515-542`); the backstop runs default-context packages (`repocontract_importers.go:49-52`) |

The scan also has no `-race`, no `-cover`, no treewalk guard, no `acs` gate and no `apicover` gate. Its importer backstop stops at 20 minutes with a capacity error (`repocontract_importers.go:15`, `:77-84`).
*Implication:* the scan repeats the closure test of the `test` gate only for `.go` files outside `testdata`, and without `-race`. For each other path under `go/`, the scan tests less than the `test` gate.

**F3.7** The 4 red runs, one by one:

| Cycle and seq | Red gates | Named red | What came next | Class (§7.2) |
|---|---|---|---|---|
| 2688 seq 350 | `test`, `apicover` | `landcmd.TestNoCLIPackageStoresDepsInAProcessGlobal` | re-audit PASS; the next scan failed and named the same test (seq 378) | caught |
| 2707 seq 284 | `test`, `apicover` | none; a panic in `gccmd` after 601.596 s | re-audit FAIL on the integration tier (13 offenders), then a repair build; no scan of this change | escape |
| 2707 seq 488 | `test` | none | re-audit PASS; the scan passed and the change landed at 20:09:55 | noise |
| 2710 seq 650 | `test` | none | re-audit WARN; the scan hit its capacity deadline (seq 676). Then it failed with `signal: killed` on tests of `cmd/evolve` (seq 688). The cycle ended with FAIL (seq 692). | escape |

Source: the `fields.tail_*` values of the four signals and the signals that follow them in `.evolve/runs/cycle-N/signals.ndjson`.
*Implication:* a skip of the whole re-check is not proven safe by wave 194. Two reds have no event that resolves them. A capacity stop and a killed run are not test results, so they do not count as `caught` (D15).

**F3.8** I ran the tree proof (D2) on all 13 green records in a `--shared` scratch clone with git 2.54.0, on 2026-12-01. For each record, the change paths and the paths that `main` moved share no path. For each record, `git merge-tree --write-tree` returned the `tree_state_sha` of the record. The text proof also holds for each record, so the two proofs agree 13 of 13 times.
*Implication:* the tree proof gives the verdict of the text proof on real data. §5.5 shows that the two proofs are equivalent, so this agreement is expected.

**F3.9** No composed tree repeats in the 13 green records.
*Implication:* a rule that reuses only an exact earlier tree skips 0 of 13 re-checks.

**F3.10** The text proof compares binary diff text (`go/internal/treedelta/treedelta.go:14-16`, `:30-37`). The package `treedelta` is protected as "the frozen diff scheme of the composition evidence" (`go/internal/guards/integrity_surface.go:61`). The ship re-proves each carry with it and with the patch-id (`go/internal/phases/ship/carry.go:97-118`).
*Implication:* the tree proof is new code beside `treedelta`. It does not change `treedelta`.

**F3.11** `ship_recovery.go` is protected with the rationale "rebase recovery must invalidate stale explanation and route through Build" (`integrity_surface.go:143`). Only the `rebound` case of `routeRebasedExplanation` reaches the identity carry (`ship_recovery.go:143-152`). Each other case invalidates the explanation and returns Build (`ship_recovery.go:153-163`).
*Implication:* the skip can live in `identityCarryForward` only. `ship_recovery.go` needs no change.

**F3.12** Each stage key must meet the shadow-stage contract ([shadow-stage-contract](shadow-stage-contract.md) §3, §4.1, §6.1). It needs one registered signal for each decision with `would_*` fields. It also needs a registry entry, a scorer, evidence in the chain and a flip verb. On `main` at `8c239d5e60`, `evolve stage` has only the verbs `verify`, `report` and `migrate`, and no `flip` verb.
*Implication:* T2a adds no new mode mechanism. It joins the registry, and its flip waits for the flip verb.

**F3.13** Wave 194 had 28 main-move failures (research F2.1). The recovery paths were rebind 13, re-audit 10, rebuild 3, debugger 1 and end 1 (`internal_time_budget.md` Q1). After each of the 4 red carries, the signal `ORCHESTRATOR_SHIP_RECOVERY_PATH` names a re-audit. The count of 13 rebinds equals the count of green carries.
*Implication:* T2a changes 17 of the 28 recoveries. The item text "each of its 28 main-move failures" is true only for the failures that reach the identity carry.

**F3.14** I applied the scope rule (D17) to the change paths of the 13 green records, with `git diff-tree -r --no-renames --name-only` on the hub store, on 2026-12-01. 11 records pass. Two records have a gap:

| Record | Paths of the gap |
|---|---|
| cycle 2688 | `go/.apicover-enforce`, `go/cmd/evolve/testdata/testaudit-baseline.json` |
| cycle 2709 | `go/.apicover-enforce`, `go/.cli-lint-baseline.json` |

12 of the 13 changes add a predicate file `go/acs/cycle<N>/predicates_test.go`. No change touches `go/acs/regression/`.
*Implication:* the scope rule keeps the full re-check for 2 of 13 green carries. It does not refuse the cycle predicates. The scan runs each added predicate with `-tags acs` (`go/internal/addedtests/addedtests.go:22-58`, `repocontract.go:515-542`), and the composed gates do not run it.

**F3.15** The registry cannot hold promotion numbers today:

- The seed type `stageSeed` has no promotion field (`go/internal/gateregistry/seed_stages.go:16-22`), and `entry()` never sets `Shadow.Promotion` (`seed_stages.go:143-155`).
- `evolve stage verify` passes `e.Shadow.Promotion` to `Score` (`go/cmd/evolve/cmd_stage.go:90`), which uses `max(MinDecisions, 1)` and never reads `WindowCycles` (`go/internal/stageevidence/score.go:295-334`, `:327`).
- Each of the 55 entries of `stage_contract_ratchet.json` has the promotion numbers 0, and `ratchetProblems` checks only the listed keys (`go/internal/gateregistry/stage_contract_ratchet.go:51-63`).
- `promotionProblems` compares the row of a key with its entry (`stage_contract_ratchet.go:88-106`).
- `TestRegistryRatchet` fails when the ratchet and the registry have different entry counts (`stage_contract_ratchet_test.go:52-62`).

*Implication:* with no change, the key reads `ready` after one clean decision. The seed, its numbers, the copy in `entry()` and the ratchet row must land in one slice, the slice that adds the key.

**F3.16** `stageevidence.Scorer` has two methods, `Name` and `Classify(Record, Outcome) Class` (`score.go:145-148`). `ScorerFor` returns the default scorer for each key (`score.go:191-193`). `stageevidence` imports 36 module-local packages (`go list -deps ./internal/stageevidence`, 2026-12-01). The decision version hashes the production files of each module-local package that the closure reaches (`go/internal/stageevidence/version.go:163-206`).
*Implication:* a decider that imports `stageevidence` puts those 36 packages into its decision version. The version then changes with unrelated edits, and `MinDecisions` stays out of reach (contract D6).

**F3.17** Three facts limit how core can resolve a red decision:

- The scan error names its failing tests only in the message text (`repocontract.go:639-641`).
- The ship binding in the run workspace holds the landed commit and its tree, and core already reads it (`go/internal/core/lost_landing_floor.go:57-76`).
- The stage session closes after the cleanup, which can remove the worktree (`go/internal/core/stage_evidence.go:94-97`).

*Implication:* the `caught` rule needs the failing tests as data. The `noise` rule must read the tree from the ship binding, not from the worktree.

**F3.18** No late check of a skipped carry runs on `main` today:

- The boundary steps on `main` run no test suite. They are loop-stop, PR merge, ratchet-tighten, sync-main, queue-apply, the build, inbox curate, selfheal, quality, latency and gc (`go/cmd/evolve/cmd_boundary.go:229-241`).
- Plan D6 keeps a `-count=1` full run at each boundary, but no boundary step runs it.
- The local floor of ADR-0177 has the profiles `batch` and `boundary`. The `batch` profile holds `make build test-integration`, `acs-durable` and `apicover-check` (`local-first-integration.md:183`, `:191`). The `boundary` profile adds Go 1.27 and `vulncheck` (`local-first-integration.md:200`).
- `make test-integration` runs with `-race` and the treewalk guard (`go/Makefile:137`).
- Slice S4 of the plan `local-first-integration-2026-12.md` adds `evolve integration verify`, and the boundary steps run it (`local-first-integration.md:224`). Its verdict record lists the red packages and tests (`local-first-integration.md:220`).
- Only slice S1 of that plan is built, and no slice is on `main` (`local-first-integration.md:5`).
- ADR-0177 decisions 18 and 19 keep lanes off `local` before slice S3 of that plan. Lane landings then follow the shadow rule of T2b.

*Implication:* at `enforce`, the only check of a skipped carry for `-race`, the treewalk guard, `acs` and `apicover` is GitHub CI. This design does not accept it. The flip must wait for slice S4 (D22).

**F3.19** Stage values reach core through protected wiring. `policyStagesOf` copies them into `config.PolicyStages` (`go/cmd/evolve/cmd_cycle_config.go:24-31`), and the manifest protects that file (`integrity_surface.go:134`). Core reads the result from its routing config, for example `cr.o.cfg.SpineFloor` (`go/internal/core/cyclerun_select.go:96`). The manifest has no fragment for `cmd_composition_wiring.go`.
*Implication:* a port or a value that `cmd_composition_wiring.go` gives to core is lane-editable. A lane edit there can turn on the skip with no flip record (contract C2).

## 4. Candidate designs

| Option | What it does |
|---|---|
| A. Skip on the tree proof | When both proofs and the scope rule hold, skip the whole re-check. The scan is the one verify of the composed tree. |
| B. Skip the repeated gates | When both proofs hold, skip `compile` and `test`, and keep `acs` and `apicover`. |
| C. Reuse an exact tree | Skip only when the composed tree already has a green re-check record. |
| D. Re-check outside the lease | Run the re-check before the recovery takes the lease. |
| E. Merge the re-check into the scan | One run of the union of both package sets, with the strictest flags. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are a synthesis of the findings.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| C1. Lane time saved (F3.3, F3.14) | 5 | 3 | 1 | 1 | 3 |
| C2. Lease hold cut (F3.4) | 5 | 3 | 1 | 4 | 3 |
| C3. Coverage of the composed tree before the push (F3.5, F3.6) | 2 | 4 | 5 | 5 | 5 |
| C4. Evidence of safety today (F3.7) | 2 | 3 | 5 | 3 | 3 |
| C5. Small build and protected surface (F3.10, F3.11) | 3 | 2 | 4 | 3 | 1 |
| C6. Fit with shadow and rollback (F3.12) | 5 | 5 | 5 | 4 | 3 |
| **Total** | **22** | **20** | **21** | **20** | **18** |

**Why each score.**

- **A.** It removes the re-check of 11 of the 13 green carries and their lease time (F3.14). It loses `-race`, the treewalk guard, `acs` and `apicover` before the push. The scope rule closes the gap of the paths that are not `.go` (F3.6). Without the scope rule, C3 is 1. The replay of F3.7 shows 1 caught, 1 noise and 2 escapes (C4).
- **B.** The time of each gate is not recorded (F3.3). `apicover` runs the closure tests again with coverage, and `gccmd` alone ran 601.596 s in it (F3.7). So the time that B saves is unknown, and it can be half of the time that A saves. B keeps `apicover`, so it stops the red of cycle 2707 seq 284 and has 1 escape (C4). B needs a record of a partial gate set (C5).
- **C.** It is safe by construction, but it skips 0 of 13 re-checks (F3.9).
- **D.** It saves no lane time. `main` can move again during the re-check, which adds rebases.
- **E.** It changes the protected scan (`integrity_surface.go:293`). It adds `-race` to the scan of each ship, which makes every ship slower.

**Why A wins.** A is the only option that removes the whole re-check from the lane time and from the lease (C1, C2). That is the purpose of T2a (research R2). Its weak points are C3 and C4. The design controls them with the scope rule (D17) and a shadow bar of zero escapes (§7), and it names B as the fallback.

**What changes our mind.**

- We switch to B if the shadow scores an escape or a noise whose red is only in `-race`, the treewalk guard, `acs` or `apicover`. The `gates` field of each decision shows the red gates (§5.6).
- We stop T2a if the shadow does not reach `ready` in six waves after T1 enforces. Six waves give about 102 decisions at the rate of wave 194 (synthesis).

## 5. The design

### 5.1 Issue

The identity carry proves that the change is byte-identical, then runs the composed re-check, then routes to Ship. The ship runs the scan on the same tree and pushes. Both runs happen inside the lease (F3.4). For `.go` files, the scan repeats the closure test of the re-check (F3.6).

### 5.2 Gap

The current design has no rule that lets the scan stand alone. It has no measure of the time of each gate (F3.3). The plan bar counts only green records (F3.2), so it cannot see the risk. The registry has no place for the numbers of a bar (F3.15).

### 5.3 Solution

The flow after a main move. The new parts are the tree proof, the scope rule, the decision record and the `identical-tree` branch.

```mermaid
flowchart TD
  E[ship error: main moved] --> R[take the lease, rebase, rebind the explanation]
  R -->|not rebound| B[invalidate the explanation, route to Build]
  R -->|rebound| T{text proof}
  T -->|differs| A[route to Audit]
  T -->|identical, stage off| G[composed re-check]
  T -->|identical, shadow or enforce| P[tree proof and scope rule]
  P --> D[decide and record]
  D -->|enforce and would_skip| W[the actor writes the identical-tree record]
  W -->|written| S[Ship: one scan, then the push]
  W -->|error| G
  D -->|shadow, or no skip| G
  G -->|green| V[write the identical-rebase record]
  V --> S
  G -->|red| A
```

### 5.4 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | A skip needs three checks: the text proof, the tree proof and the scope rule. | F3.6, F3.8, F3.10, the component note | A skip on identity alone: the scan tests less than the `test` gate for each path that is not a `.go` file (F3.6). |
| D2 | The tree proof holds when the two path lists share no path and `merge-tree` returns the composed tree. | F3.8 | `merge-tree` alone: a clean merge of two hunks in one file is not byte-identical. |
| D3 | The two proofs are equivalent where the text proof holds (§5.5). The tree proof stays as the cross-check that the component note asks for. | §5.5, F3.8 | No tree proof: the component note asks for the tree hash. No text proof: the ledger and the ship read it (F3.10). |
| D4 | A new package `go/internal/treeidentity` holds `Prove`, `Decide`, the scope rule, `Classify` and `Resolve`. It imports no module-local package. | F3.16; contract D6 (a small closure) | Code in `core`: the closure of `core` changes about every 7 cycles. |
| D5 | The policy key is `gates.identical_rebase.stage`, of type `config.GateStageSetting`, with the default `shadow`. | F3.12, plan D12 | A feature flag or an environment value: the hard rules ban both. |
| D6 | `off` keeps the flow of today and records nothing. `shadow` records and re-checks. `enforce` skips when `Decide` says so. | contract S1, S2 | A `shadow` that equals `off`: contract S1 refuses it. |
| D7 | One signal, `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW`, for each decision, from one emit function in `identity_carry_forward.go`. | contract S1 | A signal from each branch: contract S2 allows one decision home. |
| D8 | The emit function records the same fields in the chain through `o.recordStage`. | contract E1, E2; `retry_ladder.go:260-274` | A side file: contract E1 asks for evidence in the hash chain. |
| D9 | Each composed gate reports its elapsed time. The decision record carries the time of each gate. | F3.3 | No time for each gate: the choice between A and B needs it. |
| D10 | At `enforce`, a skip writes a `composition-verdict` record with the method `identical-tree` and runs no gate. | F3.2 | No record: the ship then refuses the audit binding. |
| D11 | An `identical-tree` record has the value `skipped` for each required gate. The writer refuses any other value. | F3.2 | `pass`: the runner already writes `pass` for a gate that the scope of the change skips (`cmd_composition_wiring.go:126-130`). That value means "no package needs the gate". A skip ran no gate for any package, so it needs its own value. `scan`: the scan runs neither `acs` nor `apicover` (F3.6), so the value claims a check that did not occur. |
| D12 | The ship accepts both methods and reads the newest record of either method. It re-proves an `identical-tree` record as it re-proves an `identical-rebase` record. | `carry.go:65-80`, `carry.go:97-118`; `composition.go:317-319` matches one method | A ship that trusts the record: a tampered tree id then lands. |
| D13 | A proof failure, a git error or a failed record write gives no skip. The full re-check then runs. | fail closed | A fall back to re-audit: it costs model time for a check that code can do. |
| D14 | `ship_recovery.go` does not change. A rebase that is not identical still routes through Build. | F3.11 | An edit in the recovery route: it touches the protected rule for no gain. |
| D15 | A red decision with `would_skip=true` waits in the cycle for its resolution. `treeidentity.Resolve`, a pure function, gives the resolution (§5.6). | F3.7, F3.17 | A scorer that joins ship signals: contract E3 asks for a pure function of the chain. A resolver in `core`: an edit there changes the score and does not reset the decision version (contract E4). |
| D16 | `shipwindow_lease.go` and `heartbeat.go` do not change. The G4 measure before the flip is the `recheck_ms` sum. After the flip, it is the lease-hold signal of T0 (§7.5). | F3.4; plan §6.2 (T0) | A second lease signal: T0 owns the acquisition signal, and the data then has two homes. |
| D17 | A change path under `go/` is a scope gap when `PatternOf` and `FileToPackage` disagree on it or give the module root. A path under `go/acs/regression/` is also a gap. A gap gives `would_skip=false`. | F3.6, F3.14 | A check of `.go` files only: a testdata or `go.mod` change then lands with no test of its package. A gap for all of `go/acs/`: it refuses 12 of 13 changes for cycle predicates (F3.14). The scan runs them, and the composed gates do not. |
| D18 | `treeidentity` implements the scope rule itself. A conformance test pins it to `changedpkgs`. The `stageevidence.Scorer` adapter lives in `stageevidence`, which imports `treeidentity`. | F3.16; `stageevidence` owns `Scorer` and `ScorerFor` | `treeidentity` implements `stageevidence.Scorer`: `ScorerFor` then imports it back, an import cycle. `treeidentity` imports `changedpkgs`: 7 more packages enter the closure, with 15 production commits in November 2026. |
| D19 | The seed of the key holds the promotion numbers of §7.3. The ratchet file holds the row of the key. Both land in slice 1, with the scorer adapter. | F3.15; contract C1, D3 | Numbers in the scorer: `Score` reads only the entry (`cmd_stage.go:90`). The row or the scorer in a later slice: `TestRegistryRatchet` fails in slice 1. Also, the key then has an entry with no scorer of its own. |
| D20 | At `enforce`, core reaches the skip action only through a `StageActor` port. The protected wiring of D21 fills the port from the `Enforce` value of the entry. | contract S3, D6 | An inline branch in `identityCarryForward`: the flip verb must refuse a key with no `Enforce` value (contract §6.1). |
| D21 | The stage value and the actor reach core only through protected wiring. `policyStagesOf` carries the stage into `config.PolicyStages`, and core reads it from `o.cfg`. Core calls `treeidentity.Prove` directly, with no port. The new file `go/cmd/evolve/identical_rebase_wiring.go`, in the manifest, is the one caller of the port option. It fills the port only when `policy.EffectiveStages` (`stage_keys.go:79`) reads `enforce` for the key. An empty port gives no skip. | F3.19; contract C2 | The port in `cmd_composition_wiring.go`: the file is lane-editable (F3.19). That file in the manifest: it holds the gate runner and the timing of D9, so each change to them then needs the console. |
| D22 | The key moves to `enforce` only after the `boundary` profile of the local floor runs on `main` at each boundary (§7.4 condition 6). | F3.18; the operator rule of 2026-11-30 | GitHub CI on `main` as the late check: the operator rule takes it off the landing path. This design does not count it as evidence. A flip with no late check: a red that only `-race`, the treewalk guard, `acs` or `apicover` sees then stays on `main` with no signal. |

### 5.5 The tree proof and the scope rule

`treeidentity.Prove` takes a git function and five values. The git function has the shape of `treedelta.Git` (`treedelta.go:12`), so a test can inject a fake. The values are the worktree, `base0` and `tree0` of the audit row, and `base1` and `tree1` of the worktree. They are the inputs of the text proof at `identity_carry_forward.go:27-37`. Core calls `Prove` with the git runner of the text proof, `gitCapture` (`identity_carry_forward.go:37`), so no port carries it (D21). The steps:

1. List the paths that the change touches: `git diff-tree -r --no-renames --name-only <base0> <tree0>`.
2. List the paths that `main` moved: `git diff-tree -r --no-renames --name-only <base0> <base1>`.
3. If the two lists share a path, stop with the result `shared-paths`.
4. Compute the expected tree: `git merge-tree --write-tree --merge-base=<base0>^{tree} <base1>^{tree} <tree0>`.
5. If the exit code is not 0 or the first line is empty, stop with the result `error`.
6. If the expected tree is not `tree1`, stop with the result `tree-differs`.
7. Else the result is `identical`.

Step 3 comes before step 4 for a reason. Without step 3, a clean merge of two hunks in one file passes step 6. That change is not byte-identical, because the file has a hunk from `main`. I checked on 2026-12-01 that git 2.54.0 accepts tree ids in all three positions of step 4.

**The two proofs are equivalent.** With `--full-index`, the diff text names the full blob id before and after each change path (`treedelta.go:14-16`). Equal text on both bases means equal change paths with equal blobs. So `main` moved none of the change paths, and the merge gives the composed tree. The reverse holds by the same argument. The one exception is an empty change, which the text proof refuses (`treedelta.go:37`).

This is a synthesis, and F3.8 measured 13 agreements of 13. Today the text proof routes a shared-path change to Audit before any re-check (`identity_carry_forward.go:37-40`, `ship_recovery.go:148-152`). So the record exists only when the text proof holds, and a tree proof other than `identical` is a conflict (§7.2).

**The scope rule (D17).** `treeidentity` classifies each change path from step 1. A path is a gap when one of these conditions holds:

- The path is under `go/` and is not a `.go` file. Examples: testdata, `go.mod`, `go.sum` and the baseline files.
- The path is a `.go` file under a `testdata` directory.
- The path is directly in `go/` or under `go/vendor/`.
- The path is under `go/acs/regression/`.

The first three conditions are the paths where `changedpkgs.PatternOf` and `changedpkgs.FileToPackage` disagree or give the module root `./...` (F3.6). The rule records the result `scan_scope=gap` and the first path of the gap. A path outside `go/` is not a gap. The `test` gate does not test it, and the scan runs the by-name list for it (F3.6).

`treeidentity.Decide` returns `would_skip` true only when the tree proof is `identical`, the text proof holds and `scan_scope` is `covered`. The stage does not change the decision. It changes only the action (contract S2).

### 5.6 Data

The chain record carries all of these fields. The signal center keeps 12 fields for each event. So the signal carries 11 of them: `stage`, `would_skip`, `tree_proof`, `scan_scope`, `gap_path`, `change_paths`, `outcome`, `resolution`, `gates`, `recheck_ms` and `red_keys`. The example values are from cycle 2702 (§6).

| Field | Values | Example |
|---|---|---|
| `stage` | `shadow`, `enforce` | `shadow` |
| `would_skip` | `true`, `false` | `true` |
| `tree_proof` | `identical`, `shared-paths`, `tree-differs`, `error` | `identical` |
| `scan_scope` | `covered`, `gap` | `covered` |
| `gap_path` | the first path of a gap | empty |
| `audited_base`, `audited_tree` | commit id, tree id | `4b3f76dd10…`, `99642ae33c16…` |
| `git_head`, `composed_tree`, `expected_tree` | commit id, tree id, tree id | `305f92c4e9…`, `87fdb321610e…`, `87fdb321610e…` |
| `change_paths`, `main_paths` | counts | `6`, `14` |
| `outcome` | `skipped`, `green`, `red` | `green` |
| `gates` | the status of each gate | `compile=pass,test=pass,acs=pass,apicover=pass` |
| `ms_compile`, `ms_test`, `ms_acs`, `ms_apicover`, `recheck_ms` | milliseconds | measured from slice 1 on |
| `red_keys` | the named reds, bounded as `boundedTail` bounds a tail | empty |
| `resolution` | `none`, `caught`, `noise`, `base-red`, `unresolved` | `none` |

The record has no text-proof field. The site records a decision only after the text proof holds, so the field has one value (§5.5).

The site emits the signal after the outcome is known, so each decision has one emission. A green decision, a skip and a decision with `would_skip=false` have the resolution `none`. The site emits them at once.

A red decision with `would_skip=true` is held in the memory of the cycle (D15). Let T be its composed tree, A its audited tree and K its `red_keys`. `treeidentity.Resolve` gives the first of these resolutions:

1. `base-red`: the carry parks the lane, because the reds are red on `main` too.
2. `caught`: the next scan of change A fails at the gate, names a test in K, and was not killed.
3. `noise`: the cycle ships change A, and the landed tree is T or a later green composed tree of A.
4. `unresolved`: each other case at the end of the cycle.

Rule 1 uses the park of `parkComposedRed` (`go/internal/core/composed_gate_attribution.go:45-57`). The red is on `main` before the change lands, so a skip does not make `main` red. At `enforce`, the base-red attribution of the scan parks such a lane when the scan sees the red (`integrity_surface.go:292`). Rule 2 needs the code `shiperr.CodeRepoContractGate` (`go/internal/shiperr/shiperr.go:85`). A capacity error (`shiperr.go:87`), a killed run, a red with no name and a red with no test in K give `unresolved`. Slice 2 adds the failing tests and a kill flag to the debug fields of the scan error (F3.17).

A main move before the scan does not resolve a held decision. The decision stays held, and the next scan of change A on the new tree resolves it. At `enforce`, the scan starts about 19 minutes sooner (§6), so the old tree can reach the push. A rebuild that changes A leaves the decision `unresolved`.

Rule 3 reads the tree of the ship binding in the run workspace, as `bindingWitnessesLanding` does (`lost_landing_floor.go:57-76`). It does not read the worktree (F3.17). Core resolves rules 1 and 2 at the event, in `identity_carry_forward.go` and in `recordShipError` (`go/internal/core/decision_branch.go:175`). It resolves rules 3 and 4 in `stageSession.finish`, before the recorder closes (`stage_evidence.go:74-87`). The callers of the emit function are these three places. The emit function is one (D7).

`ciparity.GateOutcome` (`go/internal/ciparity/composedgates.go:17-21`) gets a field for the elapsed time. `composedGateRun.gate` (`cmd_composition_wiring.go:134-152`) sets it.

### 5.7 Files

| File | Change | Slice |
|---|---|---|
| `go/internal/treeidentity/` (new) | `Prove`, `Decide`, the scope rule and `Classify`; `Resolve` in slice 2 | 1, 2 |
| `go/internal/core/identity_carry_forward.go` | read the stage from `o.cfg`, call `Prove` and `Decide`, and emit and record the decision. Slice 2: resolve `base-red`. Slice 3: the `enforce` branch through the port. | 1, 2, 3 |
| `go/internal/ciparity/composedgates.go` | the elapsed time in `GateOutcome` | 1 |
| `go/cmd/evolve/cmd_composition_wiring.go` | time each gate, and nothing more (D21) | 1 |
| `go/internal/policy/routing_gates.go` | the block `gates.identical_rebase` with the field `stage` | 1 |
| `go/internal/policy/stage_keys.go` (protected) | the reader of the key | 1 |
| `go/cmd/evolve/cmd_cycle_config.go` (protected) | `policyStagesOf` copies the stage of the key into `config.PolicyStages` | 1 |
| `go/internal/config/policy_stages.go`, `rollout.go` | the field of the key in `PolicyStages` and `RolloutStages`; `ApplyPolicyStages` parses it | 1 |
| `go/internal/gateregistry/seed_stages.go` (protected) | the stage seed: signal, emit site, fields, closure `internal/treeidentity`, the field `promotion` with the numbers of §7.3 and its copy in `entry()`. Slice 3: the field `enforce` and the actor adapter. | 1, 3 |
| `go/internal/gateregistry/stage_contract_ratchet.json` (protected) | the row of the key: rules, signal, fields, emit site, promotion | 1 |
| `go/internal/stageevidence/score.go` (protected) | the scorer adapter over `treeidentity.Classify`; `ScorerFor` returns it for the key | 1 |
| `go/internal/guards/integrity_surface.go` (protected) | the fragment `/go/internal/treeidentity/`; in slice 3 the fragments of `carry.go`, `identity_carry_forward.go`, `identical_rebase_wiring.go` and its test | 1, 3 |
| `go/internal/core/decision_branch.go` | resolve a held decision at a scan error (rule 2) | 2 |
| `go/internal/core/stage_evidence.go` (protected) | resolve each held decision before the recorder closes (rules 3 and 4) | 2 |
| `go/internal/phases/ship/repocontract.go` (protected) | the failing tests and the kill flag in the debug fields of the scan error | 2 |
| `go/internal/core/stage_actor.go` (new) | the `StageActor` port and its option | 3 |
| `go/cmd/evolve/identical_rebase_wiring.go` (new, protected) | the one caller of the port option: it fills the port from the `Enforce` value of the entry, only at `enforce` (D21) | 3 |
| `go/internal/adapters/ledger/composition.go` (protected) | the method `identical-tree` and its rule (D11) | 3 |
| `go/internal/adapters/ledger/evidence_restore.go` (protected) | `identical-tree` in `slotsFor`, so a lost diff is rebuilt from git (`evidence_restore.go:150-158`) | 3 |
| `go/internal/phases/ship/carry.go` | accept and re-prove `identical-tree`; read the newest record of either method (D12) | 3 |

Three files of the item do not change. `ship_recovery.go` keeps its routes (D14). `shipwindow_lease.go` and `heartbeat.go` belong to T0 (D16). `composition_carryforward.go` also does not change, because `runGateSet` already returns the outcomes that D9 extends.

**The enforce actor (D20).** The `Enforce` value of the entry is an adapter in the seed. It reads the bases, the trees, the worktree and the audit reference from the stage input. It derives the two diffs with `treedelta.Delta` and writes the `identical-tree` record through `ledger.WriteCompositionVerdict`. Core calls the port, which only `identical_rebase_wiring.go` fills (D21), and routes to Ship when the actor returns no error. An error or an empty port runs the full re-check (D13).

### 5.8 Failure modes

| Failure | Effect | Evidence |
|---|---|---|
| A git step of the tree proof fails | no skip; full re-check | `tree_proof=error` and the reason |
| The two path lists share a path | no skip; full re-check | `tree_proof=shared-paths`, a conflict for the scorer |
| The expected tree is not the composed tree | no skip; full re-check | `tree_proof=tree-differs`, a conflict for the scorer |
| A change path is a scope gap | no skip; full re-check | `scan_scope=gap` and `gap_path` |
| The actor cannot write the `identical-tree` record | no skip; full re-check (D13) | the reason in the decision record |
| The chain record write fails | the recorder faults; the seal reports the gap | `ORCHESTRATOR_STAGE_EVIDENCE_FAULT` (`stage_evidence.go:15`, `:26`) |
| The ship cannot re-prove an `identical-tree` record | the change re-audits, as today | `SHIP_CARRY_NOT_REPROVEN` (`carry.go:17-21`) |
| The scan of the skipped tree is red | the push stops, as today | `SHIP_REPO_CONTRACT_GATE` |
| The lease is lost during the scan | rebase again, as today | `ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN`, then `SHIP_GIT_FLEET_REBASE_NEEDED` |

## 6. Worked example: cycle 2702

The values come from the ledger record of cycle 2702, from the time budget (research F2.3) and from the replays of F3.8 and F3.14.

1. The audit of cycle 2702 bound the tree `99642ae33c16…` on the base `4b3f76dd10…`.
2. At 04:01:06 the ship failed with `SHIP_GIT_FLEET_REBASE_NEEDED`, because `main` had moved to `305f92c4e9…`.
3. The recovery took the lease, rebased and rebound the explanation. The composed tree was `87fdb321610e…`.
4. The text proof held. The change touched 6 paths, `main` moved 14 paths, and they share none.
5. `merge-tree` returned `87fdb321610e…`, which equals the composed tree.
6. The scope rule passed: 3 Go files, 1 cycle predicate and 2 paths outside `go/`.
7. Today the re-check ran for about 19.3 minutes, all four gates passed, and the record was written at 04:20:40.
8. The scan then ran for 12.7 minutes on 83 packages, and the change landed at 04:34:12.

At `enforce`, step 7 writes the `identical-tree` record and runs no gate. The ship goes from step 6 to step 8. The ship span of cycle 2702 was 33 minutes, and the estimate at `enforce` is about 14 minutes. The lease hold falls by the same 19.3 minutes. These two numbers are an estimate. The shadow measures the real time of each gate (D9).

Cycle 2709 shows the other branch. Its change adds `go/.cli-lint-baseline.json` (F3.14). The `test` gate runs the full suite for that file, and the scan runs only the by-name list. So `scan_scope=gap`, and the full re-check runs at each stage.

## 7. Shadow measurement and the enforce bar

### 7.1 What the shadow records

At `shadow`, each identity carry runs the full re-check, and the re-check decides. The site records one decision with the fields of §5.6, after the resolution of a held decision (D15).

### 7.2 How the scorer classes a decision

The default scorer counts an escape only from `Outcome.Failed`, and the seal does not fill that list (`go/internal/stageevidence/seal.go:63-65`). So T2a adds its own classes. `treeidentity.Classify` takes the record fields and returns a class name. It imports nothing from `stageevidence` (D18). The adapter in `stageevidence` maps each name to a `stageevidence` class, and `ScorerFor` returns the adapter for the key. The verdict is then a pure function of the chain (contract E3).

| Class | Rule on the record fields | Class of `stageevidence` | Wave 194 |
|---|---|---|---|
| agree | `would_skip=true`, `outcome=green` | `none` | 11 |
| kept | `would_skip=false`, `scan_scope=gap`, `tree_proof=identical` | `none` | 2 (2688, 2709) |
| caught | `would_skip=true`, `outcome=red`, `resolution=caught` | `none` | 1 (2688 seq 350) |
| noise | `would_skip=true`, `outcome=red`, `resolution=noise` | `none` | 1 (2707 seq 488) |
| base-red | `would_skip=true`, `outcome=red`, `resolution=base-red` | `none` | 0 |
| escape | `would_skip=true`, `outcome=red`, `resolution=unresolved` | `escape` | 2 (2707 seq 284, 2710 seq 650) |
| conflict | `tree_proof` is `shared-paths` or `tree-differs` | `conflict` | 0 (F3.8) |
| false stop | `would_skip=false`, `tree_proof=error`, `outcome=green` | `false_stop` | 0 (F3.8) |

An unresolved red counts as an escape. This rule fails closed: a red that the lane never tested again is a red that a skip can land.

The replay assumes `scan_scope=covered` for the 4 red carries. Their audited trees are not in the ledger (F3.2). The assumption gives the highest escape count, so it is the fail-closed case.

### 7.3 The promotion data

The seed of the key holds these numbers in its field `promotion` (D19). `entry()` copies them into `Shadow.Promotion` (`go/internal/gatecontract/shadow.go:40-46`). `evolve stage verify` passes them to `Score` (`cmd_stage.go:90`). The row of the key in `stage_contract_ratchet.json` holds them, so a lane cannot lower them (contract C1).

| Field | Value | Reason |
|---|---|---|
| `MaxEscapes` | 0 | G1 comes first. |
| `MaxFalseStops` | 0 | A proof error is a defect to fix before enforce. |
| `MinDecisions` | 70 | The bound on the escape rate below. |
| `WindowCycles` | 0 | `Score` does not read it (F3.15). The bar counts all decisions of one decision version. |
| `MaxFalseStopPct` | 0 | The field is for F7 of the contract only. |

**The bound.** `Score` counts each decision, also a decision with `would_skip=false` (`score.go:270-271`). In wave 194, 11 of 13 green carries passed the scope rule (F3.14). At that share, 70 decisions hold about 59 skip decisions. Zero escapes in 59 skip decisions bound the escape rate at 4.95% with 95% confidence (1 − 0.05^(1/59)).

At the same share, 20 decisions hold about 17 skip decisions, and the bound is 16.2%. So 20 clean decisions cannot tell the rate of wave 194, 2 escapes in 17, from zero. At 17 decisions for each wave, 70 decisions take about 4.1 waves.

The review asked for the bound in the verdict output. We do not add it. It needs a new field in the protected `stageevidence.Result` for every key, and it is a function of the counts that `verify` already prints. The flip record cites the output of `verify` (contract §6.1), and the operator states the accepted bound there.

`Score` also refuses `ready` when a decision is a conflict (`score.go:331`). The value of `MinDecisions` is a synthesis from wave 194.

### 7.4 The enforce bar

The key moves to `enforce` only when all seven conditions hold:

1. `evolve stage verify gates.identical_rebase.stage` returns `ready` on an intact chain (§7.3).
2. The `ready` verdict counts only decisions of the version after slice 2 (contract E4).
3. The actor, the ledger method and the ship re-proof are on `main` (slice 3), with their tests green.
4. The entry of the key has an `Enforce` value (contract S3, §6.1 condition 3).
5. The flip uses the flip verb of contract §6.1. That verb is not on `main` today (F3.12).
6. The local floor runs on `main` at each boundary (D22). Slice S4 of the plan `local-first-integration-2026-12.md` delivers it (F3.18). Its `boundary` profile must hold `make test-integration` with `-race` and the treewalk guard, `acs-durable` and `apicover-check`. Its verdict record must name the red packages, so that rollback event 2 can read it. A boundary step that runs the same commands and writes the same record also meets this condition. Until one of them is on `main`, the key stays at `shadow`.
7. The `verify` output lists no incomplete scope of a cycle after slice 2. `Score` drops such a scope and its held reds (`score.go:321-324`, `cmd_stage.go:169`).

The design does not argue for an enforce at once. The rule removes a check. It does not remove a fault in the check, so the exception of the plan does not apply.

**The baseline is not ready.** A replay of wave 194 gives 11 agree, 2 kept, 1 caught, 1 noise and 2 escapes (§7.2). The two escapes block `ready`, and 17 decisions are fewer than 70. Test 12 of §9 pins each count and the escape count.

**Where the decisions come from.** The identity carry runs only in a lane cycle, so the shadow records a decision only at a lane ship. Under the operator rule of 2026-11-30, waves do not push, and ADR-0177 keeps lanes off `local` before slice S3 (F3.18). So the count of condition 1 starts when lanes land through the local landing.

**The link to T1.** The three unnamed reds of F3.7 have the marks of an overloaded host: a panic after 601.596 s, a capacity stop and a `signal: killed`. The 15-minute load average of the host reached 37.73 on 14 cores in wave 194 (research F1.7). T1 targets that overload. This is a synthesis. The bar does not assume it, and the shadow measures it.

### 7.5 What the shadow measures for the after value

- The lane minutes that a skip saves: the sum of `recheck_ms` over the `agree` decisions.
- The lease minutes that a skip saves: the same sum. The re-check runs inside the lease from start to end (F3.4), so each re-check minute is a lease minute. This is the G4 measure before the flip.
- The share of the identity carries that the design skips: decisions with `would_skip` true over all decisions.

On `main` at `8c239d5e60`, the ship-window codes are only `ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN` (`go/internal/core/shipwindow_hold.go:13`), `SHIP_WINDOW_LEASE_BROKEN` (`go/internal/phases/ship/shipwindow_lease.go:13`) and `SHIP_MAIN_FAST_FORWARDED` (`go/internal/phases/ship/shipwindow_sync.go:17`). No signal has the start and the end of a lease hold. At `enforce`, a skip runs no re-check and has no `recheck_ms`. So the after value of G4 and the replay of item 6 come from the lease-hold signal of T0. The after report waits for T0, and the bar of §7.4 does not.

## 8. Rollback

1. Set `gates.identical_rebase.stage` to `shadow` in `.evolve/policy.json`.
2. From the next load of the policy, each identity carry runs the full re-check again.
3. Keep the `identical-tree` records. The ship reads both methods at each stage (D12).
4. Write an incident record for the cause of the rollback.

Roll back when one of these events occurs:

- the attribution of a red `main` names a commit that an `identical-tree` carry landed;
- a boundary verdict record (§7.4 condition 6) names a red package in the closure of an `identical-tree` carry since the last boundary;
- the scorer finds an escape in a later shadow window.

The value `off` also restores the full re-check, but it stops the evidence. Use `shadow` for a rollback.

## 9. Acceptance tests, red first

Each behavior test fails on `main` at `8c239d5e60` because of its behavior, and passes after its slice. Tests 9, 10, 16 and 22 are guards. They fail on `main` only because the key or the package does not exist yet. They pin a behavior that exists today. The names are proposals, and the builder can change them.

| # | Behavior | Proposed name | Package | Slice | Serves |
|---|---|---|---|---|---|
| 1 | At `enforce`, a byte-identical carry with no scope gap calls a spy actor through the port, runs no composed gate and routes to Ship. | TestIdentityCarry_EnforceReachesTheActorThroughThePortAndSkipsTheGates | `core` | 3 | item 2, contract S3 |
| 2 | At `shadow`, the gates run once, the decision has `would_skip=true`, and a red gate still declines. | `TestIdentityCarry_ShadowRunsTheGatesAndRecordsTheDecision` | `core` | 1 | item 4 |
| 3 | `Prove` gives `shared-paths` when a change and a `main` move edit one file in two hunks that merge clean. | `TestTreeIdentity_ASharedPathRefusesACleanMerge` | `treeidentity` | 1 | item 3 |
| 4 | An extra path in the composed tree gives `tree-differs`. | `TestTreeIdentity_AnExtraPathInTheComposedTreeRefuses` | `treeidentity` | 1 | D2 |
| 5 | A failed git step gives `error` and no skip. | `TestTreeIdentity_AGitErrorRefusesTheSkip` | `treeidentity` | 1 | D13 |
| 6 | `Decide` refuses the skip when the tree proof is `identical` and the text proof does not hold. | `TestDecide_ATreeProofWithoutTheTextProofRefuses` | `treeidentity` | 1 | D3 |
| 7 | The ship accepts a valid `identical-tree` record, and refuses one with a changed `tree_state_sha`. | TestShip_AnIdenticalTreeCarryLandsOnlyWhenItReProves | `phases/ship` | 3 | D12 |
| 8 | The writer refuses `pass` or `scan` in an `identical-tree` record, and `skipped` in an `identical-rebase` record. | TestWriteCompositionVerdict_IdenticalTreeRecordsEachGateAsSkipped | `adapters/ledger` | 3 | D11 |
| 9 | Guard: at `enforce`, a rebase that is not identical still invalidates the explanation and routes to Build. | TestRecovery_ARebaseThatIsNotIdenticalRoutesThroughBuildAtEnforce | `core` | 3 | D14, G2 |
| 10 | Guard: after `enforce`, the rollback value `shadow` runs the gates again. | TestIdentityCarry_TheRollbackValueRestoresTheFullRecheck | `core` | 3 | item 7 |
| 11 | The plan test: a lane that rebases to the same tree lands with no composed re-check and one scan. | TestLaneLandsWithOneScanAfterAByteIdenticalRebase | `core` | 3 | item 1, plan §6.1 |
| 12 | The scorer classes the 17 decisions of wave 194 as 11 agree, 2 kept, 1 caught, 1 noise and 2 escapes, with `Escapes=2` and `not ready`. | `TestScore_Wave194ReplayIsNotReady` | `stageevidence` | 1 | item 5 |
| 13 | With the `Promotion` of the registry entry, 70 clean decisions and one record with `resolution=unresolved` give `not ready`. | `TestScore_OneUnresolvedRedBlocksSeventyCleanDecisions` | `stageevidence_test` | 1 | §7.3 |
| 14 | `Resolve` gives `caught` only for a gate red that names a test in K. A capacity error, a killed run, an unnamed red or no overlap give `unresolved`. It gives `noise` from the tree of the ship binding, `base-red` at a park, and keeps a decision held across a main move. | TestResolve_EachEventGivesItsResolution | `treeidentity` | 2 | D15 |
| 15 | A change with a testdata file, with `go.mod`, with a `.go` file under testdata or under `go/acs/regression/` gives `scan_scope=gap` and no skip. | `TestTreeIdentity_ANonGoChangeUnderGoRefusesTheSkip` | `treeidentity` | 1 | D17 |
| 16 | Guard: for each tracked path under `go/` and a fixed table, the scope rule matches the disagreement of `PatternOf` and `FileToPackage`. | `TestTreeIdentity_TheScopeRuleAgreesWithChangedpkgs` | `treeidentity` | 1 | D18 |
| 17 | A held red decision is recorded once, with its resolution, from the carry, the scan error or the finish. | TestIdentityCarry_ARedDecisionIsRecordedOnceWithItsResolution | `core` | 2 | D15 |
| 18 | The entry of the key carries the numbers of §7.3, and the ratchet refuses a lower `MinDecisions`. | `TestStageEntries_TheIdenticalRebaseEntryCarriesItsPromotion` | `gateregistry` | 1 | D19 |
| 19 | `evolve stage verify gates.identical_rebase.stage` on a fixture chain of 69 clean decisions prints `not ready`. | `TestStageVerify_TheIdenticalRebaseKeyNeedsSeventyDecisions` | `cmd/evolve` | 1 | D19 |
| 20 | With both methods in the ledger, the ship binds the newest record. A lost diff of an `identical-tree` record is restored from git. | TestShip_TheNewestCarryOfEitherMethodBinds, TestRestore_AnIdenticalTreeRecordRebuildsItsDiffsFromGit | `phases/ship`, `adapters/ledger` | 3 | D12 |
| 21 | The port option has one caller outside the tests, `identical_rebase_wiring.go`. At `shadow` the port stays empty. At `enforce` it holds the `Enforce` value of the registry entry. | TestIdenticalRebaseActor_IsFilledOnlyFromTheRegistryEntry | `cmd/evolve` | 3 | D21 |
| 22 | `policyStagesOf` copies the stage of the key into `config.PolicyStages`, and `ApplyPolicyStages` puts it in the routing config. | `TestPolicyStagesOf_CarriesTheIdenticalRebaseStage` | `cmd/evolve` | 1 | D21 |

Test 16 imports `changedpkgs` in a test file only. The decision version hashes production files only (`version.go:137`, `:155`), so the closure of `treeidentity` stays small.

Item 6 of the item asks for a replay after enforce. That replay is the after measure of §7.5. A test cannot give it before the flip.

**Mutation probes.** Each probe must make a named test fail:

- Remove step 3 of §5.5: test 3 fails.
- Make `Decide` ignore the text proof: test 6 fails.
- Remove the scope rule from `Decide`: test 15 fails.
- Read the stage as `enforce` at `shadow`: test 2 fails.
- Let the ship accept an `identical-tree` record with no re-proof: test 7 fails.
- Count a capacity error as `caught`: test 14 fails.
- Drop `promotion` from `entry()`: test 18 fails.
- Drop the ratchet row of the key: `TestRegistryRatchet` fails.
- Fill the port from `cmd_composition_wiring.go`, or at `shadow`: test 21 fails.

**Coverage.** Each new or changed function is at 100.0% statement coverage, as the item asks.

## 10. Build slices

Each slice is a console unit, and it lands through the local landing of ADR-0177. The console commits it with `evolve ship --class manual`, which pushes nothing at `local`. It records the unit with `evolve integration record --branch` (`local-first-integration.md:323-324`), and `evolve integration batch` lands it. No slice opens a PR, and no wave pushes.

### 10.1 Slice 1, the first unit: the shadow, with no change in behavior

- Add the package `go/internal/treeidentity` with `Prove`, `Decide`, the scope rule (§5.5) and `Classify` (§7.2). Add tests 3, 4, 5, 6, 15 and 16.
- Add the key `gates.identical_rebase.stage` with the default `shadow` and its reader. Carry its value through `policyStagesOf` and `config.PolicyStages` into `o.cfg` (D21), with test 22.
- Add the stage seed with the field `promotion`, its copy in `entry()` and the numbers of §7.3. Add the row of the key to `stage_contract_ratchet.json` (D19).
- Add the scorer adapter to `stageevidence`, and let `ScorerFor` return it for the key.
- Add `/go/internal/treeidentity/` to `ProtectedSurfaceManifest`.
- Register `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW` in `core`, and emit it from one function in `identity_carry_forward.go`.
- Record each decision through `o.recordStage` at once. A red decision gets `resolution=unresolved` until slice 2.
- Add the elapsed time to `ciparity.GateOutcome`, and set it in `composedGateRun.gate`.
- Add tests 2, 12, 13, 18 and 19.

The slice changes no route and skips no gate. It touches five protected surfaces: `policy/stage_keys.go`, `gateregistry/`, `stageevidence/`, `cmd_cycle_config.go` and the manifest. Their rows are `integrity_surface.go:274`, `:270`, `:271`, `:134` and `:228`. So the console builds it. Two guards must stay green with no new row in the violation baseline. They are the stage conformance tests (`go/internal/gateregistry/stage_conformance_test.go:220-247`) and `TestRegistryRatchet` (`stage_contract_ratchet_test.go:52-62`).

In the slice 1 version, `Classify` counts each red with `would_skip=true` as an escape, because its resolution is `unresolved`. So that version reads `ready` only with no such red at all. Condition 2 of §7.4 still keeps it out of the count.

### 10.2 Slice 2: the resolution

- Add `treeidentity.Resolve` with the rules of §5.6.
- Add the failing tests and the kill flag to the debug fields of the scan error.
- Hold each red decision with `would_skip=true` until its resolution (D15, §5.6).
- Add tests 14 and 17.

Slice 2 adds `Resolve` to the closure of `internal/treeidentity`, so it starts a new decision version (contract E4). The slice 1 records, with their placeholder `unresolved`, never count. The count of §7.4 starts after slice 2. The closure stays `[internal/treeidentity]`, and `stageevidence` imports `treeidentity`, never the reverse (D18).

### 10.3 Slice 3: the enforce path

- Add the method `identical-tree` to the ledger writer with the rule of D11, and to `slotsFor`.
- Let the ship accept and re-prove the method, and bind the newest record of either method (D12).
- Add the `StageActor` port to core, and the field `enforce` and the actor adapter to the seed.
- Add `go/cmd/evolve/identical_rebase_wiring.go`, the one file that fills the port (D20, D21).
- Add the `enforce` branch in `identityCarryForward`, through the port.
- Add `carry.go`, `identity_carry_forward.go`, `identical_rebase_wiring.go` and its test to `ProtectedSurfaceManifest`.
- Add tests 1, 7, 8, 9, 10, 11, 20 and 21.

Slice 3 does not change the closure of `internal/treeidentity`, so the count of slice 2 continues. Slice 3 can land during the shadow. At `shadow` it changes nothing. The flip comes after the bar of §7.4.

## 11. Guards

| Rule | Guard | State |
|---|---|---|
| A skip needs both proofs and the scope rule. | tests 3 to 6 and 15, and the mutation probes | planned (slice 1) |
| The scope rule matches the scope of the `test` gate. | test 16 | planned (slice 1) |
| A rebase that is not identical routes through Build. | the protected entry at `integrity_surface.go:143`; test 9 | entry in force; test planned (slice 3) |
| No record claims a gate that did not run. | the writer rule of D11; test 8 | planned (slice 3) |
| The ship re-proves each carry. | `reProveCarry` (`carry.go:97-118`); test 7 | in force for `identical-rebase`; planned for `identical-tree` |
| The promotion numbers cannot fall. | the ratchet row of the key; `TestRegistryRatchet`; test 18 | planned (slice 1) |
| The stage value and the actor reach core only through protected wiring. | `policyStagesOf` (`integrity_surface.go:134`); the fragment of `identical_rebase_wiring.go`; tests 21 and 22 | projection in force; test 22 planned (slice 1); port and test 21 planned (slice 3) |
| A lane cannot edit the decider, the resolver or the skip site. | `ProtectedSurfaceManifest` fragments of `treeidentity`, `identity_carry_forward.go`, `identical_rebase_wiring.go` and `carry.go` | planned (slices 1 and 3) |
| A skipped carry gets a late check on `main`. | §7.4 condition 6: the `boundary` profile of the local floor at each boundary | planned: slice S4 of the plan `local-first-integration-2026-12.md` |
| The stage key meets the contract. | the stage conformance tests | in force |
| An `enforce` needs a flip record. | contract C2 | partial: the flip verb is not on `main` |
| The diff scheme of the evidence does not change. | the protected entry at `integrity_surface.go:61` | in force |

## 12. Limits

- At `enforce`, `-race` on the closure, the treewalk guard, `acs` and `apicover` leave the path before the push of a carry. On `main` today, no later check runs them: the boundary steps run no test suite, and the local floor is not on `main` (F3.18). So condition 6 of §7.4 keeps the key at `shadow` until slice S4 of the local-first plan runs the `boundary` profile at each boundary. GitHub CI is not a late check in this design.
- The sample is small. Zero escapes in 70 decisions bound the escape rate at about 5%. No sample proves a rate of zero.
- At `enforce`, the re-check no longer runs, so the scorer has no new red to class. After the flip, the only monitors are the rollback events of §8.
- At `enforce`, a skip writes no record to `.evolve/scoped-recheck-shadow.ndjson`, because `recordScopedShadow` runs inside the gate runner (`cmd_composition_wiring.go:115`). The measure of plan T3 loses those samples. T3 can take its samples while T2a is at `shadow`.
- A red that only the old `main` causes resolves as `noise` when the change lands green on a later `main` (§5.6 rule 3). At `enforce`, such a tree lands only if `main` does not move before the push. The `boundary` profile of condition 6 covers it.
- T2a does not lift the landing ceiling of research F2.2. T2b does.
- T2a does not change the 11 recoveries that do not reach the identity carry (F3.13).
- If the process stops before the seal, a held decision is lost. The seal then reports the scope as incomplete, and its decisions do not count (contract E2). Condition 7 of §7.4 refuses the flip while such a scope exists.
- The tree proof sees only what git tracks. A gate that reads an untracked file is outside the proof, as it is outside the text proof.

## 13. Open questions

- **Q1. Which item delivers the flip verb?** Contract §6.1 names `evolve stage flip`, and it is not on `main` (F3.12). T2a cannot enforce before it. Recommendation: the console links T2a to the item of the flip verb.
- **Q2. Is an unresolved red an escape?** This spec says yes (§7.2). Wave 194 has two. If T1 does not remove the unnamed reds, the bar can stay out of reach. Recommendation: keep the rule, and revisit only with T1 data in hand.
- **Q3. Does the plan text change?** Four points differ from the plan. Recommendation: correct §6.2 of the plan in the unit that lands the plan through the local landing.
  - The plan and the item count 13 re-checks and 28 failures. The real counts are 17 and 17 of 28 (F3.1, F3.13).
  - Plan D6 says that the composed verify runs the full required set. T2a is an exception for a carry that passes all three checks of D1.
  - The plan bar is agreement on the 13 green records. This spec uses the bar of §7.4, because the 13 green records hold no red (F3.2).
  - The plan acceptance says that each of the 28 failures takes one scan. With the scope rule, 11 of the 13 green carries skip (F3.14).
