# Plan: no unjudged result of the whole-tree guard pack counts as green

- **Status:** proposed, 2026-12-05, round 2. Design only. No code changes in this document.
- **Base:** `27458d57ee`. Each `path:line` below is read in the worktree of this base.
- **Related:** [the T2a spec](../architecture/throughput-t2a.md), [the shadow-stage contract](../architecture/shadow-stage-contract.md), [the 10x plan](pipeline-throughput-10x-2026-11.md), [the ship window plan](ship-window-verify-outside-2026-12.md).
- **Evidence files:** the console reading `readings/whole-tree-guards-in-floor.md`, the decisions log `decisions.tsv` (2026-12-05 08:0x to 09:35Z) and `readings/wave199-retrospective.md`. They are in the scratchpad of the console, so I cite them as "reading", "log" and "retro". Facts that I re-read in code carry a `path:line`.
- **Method:** "measured" means a number from a run, with its source. "Estimate" means our own arithmetic. "Synthesis" means our own inference.
- **Round 2:** three review seats (architecture, code review, docs review) read round 1. This round fixes each CRITICAL, HIGH and MAJOR finding, and the small MEDIUM findings. Section 16 maps each finding to its fix.

**Terms used throughout:**

- **Pack:** the repo-contract scanner pack. It runs `Packages()` (16 whole-package patterns) and the by-name selection `repoContractSelectionsFor(changed)` (`go/internal/phases/ship/repocontract.go:33-39`, `go/internal/repocontract/repocontract.go:21`).
- **Floor:** the build handoff floor. It has a Static tier and a Tests tier (`go/internal/core/build_handoff_floor.go:40-59`). The Tests tier runs only when the Static tier is clean.
- **Fast tier:** the new tier of this plan. It runs `Packages()` and the part of the pack selection that is not heavy. It sits inside the Static tier.
- **Heavy packages:** the three packages `./cmd/evolve`, `./internal/bridge` and `./internal/core`. They cost 138.7 s serial (F13).
- **Heavy tier:** the existing Tests-tier run of the whole pack. It keeps its 120 s deadline.
- **Unjudged:** a run that ended with no verdict. A deadline, a dead context, a pack error, a tree that moved and a pack that did not run each give "unjudged". Unjudged is never green.
- **Tree key:** the id of the tree that a receipt judged. It is a typed value, and its zero value matches nothing (D10).
- **Receipt:** a small file in the cycle workspace. It names a tree key, a tier, an outcome and a cause. It follows the pattern of the self-check receipt (`go/internal/core/builder_selfcheck_receipt.go:14-30`).
- **Gate caller:** `BuildHandoffFloor.Review` (`build_handoff_floor.go:69-74`). The orchestrator calls it at the end of the build phase and in the correction loop (`go/internal/core/host_effects.go:25-35`, `contract_escalation.go:241-248`, `resume.go:428`).
- **Before-close caller:** the builder self-check. It calls `Failures` in a goroutine of the bridge and drops the result on a dead context (`builder_selfcheck.go:80-90`).
- **Escape:** a T2a decision with `would_skip=true` on a tree whose composed re-check is red.

## 1. Request

The console asked for a fix after wave 199. The operator approved this direction on 2026-12-05 at 09:34Z. The log records it in these words: "fail-open fix direction A (fast whole-tree guard tier, fail closed, own 60 s budget + 1 retry + recorded verdict; protected wiring line cmd_cycle_config.go) + C (record the full pack verdict finished/unjudged) + T2a requires a recorded green FINISHED guard result for tree0".

The brief adds four tasks. Score A, B (raise the deadline to 600 s and fail closed), C alone and the combination. Decide. Name the components, the protected lines, the stage, the tests and the cost per floor. Bound the cold-cache risk. Name the cause of the timeouts that ran 1 to 2 ms.

Round 2 changes one part of the approved direction. The console decided that a retry must not double the load when the host is slow (D2). The plan therefore has one try and no retry.

## 2. Facts

| Id | Fact | Source |
|---|---|---|
| F1 | The production floor already runs the pack. The Tests tier appends `RepoContractFloorChecks(repoContractPack)`. | `go/cmd/evolve/cmd_cycle_config.go:55-57` |
| F2 | The pack has a 120 s deadline. | `go/internal/core/repo_contract_floor.go:17`, used at `:69` |
| F3 | A deadline with no red gives `PackDeadlineError`. `RepoContractFloorChecks` wraps the judge in `FailOpen`. `FailOpen` logs a WARN and returns nil, which is a pass. | `repo_contract_floor.go:73-75`, `:21-23`, `go/internal/core/base_red_floor.go:33-42` |
| F4 | `FailOpen` also turns `PackExitError` (the pack exits nonzero and names no test) into a pass. | `repo_contract_floor.go:76-78`, `:118-123` |
| F5 | In the wave-199 `loop.log`, 27 lines say "did not finish inside the 2m0s deadline": 16 ran 2m0.27s to 2m1.47s, 10 ran 1 ms and 1 ran 2 ms. The same log has 11 lines "scanner pack RED". The retro counted 23 at 09:29Z (13 and 10). The log grew while the wave drained. | `.evolve/logs/20261205T045136Z/loop.log`, counted on 2026-12-05 |
| F6 | Cycle 2800 passed two floor rounds with the pack unjudged. Round 1 ran 120.5 s and round 2 ran 120.28 s. | reading §Headline |
| F7 | The guard of 2800 is `cycleoutcome.TestLaneScopeProjection_SingleWireShapeDeclaration`. Two non-test files declare `json:"todo_ids"`: `committedset.go:52` and the file `internal/bridge/stopreview_cap.go` of cycle 2800. The test is green on main. | `go/internal/committedset/committedset.go:52`, log 08:11:16Z |
| F8 | The composed re-check caught it at 08:07Z (red). The ship gate named it again at 08:30:54Z. | log 08:10:01Z, reading §3 |
| F9 | Cycle 2798 was caught by the floor Static pass of the pack at 06:39:44Z, 7 min 40 s after the cover step began. | reading §Headline |
| F10 | T2a passes the literal `true` as the text proof: `treeidentity.Decide(proof, true)`. `WouldSkip` is `textProof && ProofIdentical && ScopeCovered`. | `go/internal/core/identical_rebase_decision.go:44`, `go/internal/treeidentity/scope.go:51-54` |
| F11 | The T2a shadow recorded `would_skip=true` on the real red of 2800. The bar is 0 real escapes. Wave 199 has 1. | log 08:11:16Z, retro |
| F12 | The scope rule `isGap` only checks that the changed files sit under the ship scan. Nothing checks that the audited tree was green. | `scope.go:34-41` |
| F13 | The whole pack costs 280 s serial. `./cmd/evolve` takes 79.5 s, `./internal/bridge` 31.1 s and `./internal/core` 28.1 s. These three sum to 138.7 s. | reading §2 (measured, warm cache, load 20 to 24) |
| F14 | The fast set (all but those three) costs 141.7 s serial. Run as the pack runs it (two parallel `go test` calls, 25 packages, 67 selected tests and the 16 patterns), the wall time is 14.8 s. `cycleoutcome` alone takes 2.1 s and `committedset` 5.1 s. | reading §2, `scratchpad/wtg/log3.txt` (measured, warm cache, load about 20) |
| F15 | No cold-cache run was made. The reading calls 14.8 s "a floor, not a ceiling". | reading §2 |
| F16 | The commit gate already fails closed on a pack error: a deadline error gives `ExitFail`. The ship gate runs the pack with no deadline of its own. The build floor is the one floor that fails open. | `go/internal/commitgate/lanes.go:189-203`, `go/internal/cli/guardcmd/commitgate.go:18-24`, `go/internal/phases/ship/repocontract.go:446-480` |
| F17 | The Static tier is shared. The build floor, the before-close self-check of the live builder session and `evolve selfcheck build` all run `productionStaticFloorChecks`. | `cmd_cycle_config.go:46-52`, `go/internal/core/builder_selfcheck.go:58-90` |
| F18 | The `repocontract` package holds a completeness guard. `TestPackages_HoldEveryTestThatReadsTheWholeTree` forces each tree-reading test into the pack. | `go/internal/repocontract/packages_test.go:16-27` |
| F19 | The existing gate registry has a floor entry for the pack: `repo-contract-floor`. | `go/internal/gateregistry/seed_floors.go:20-24` |
| F20 | The pack runs more than `TreeReadingTests()`. It runs `Packages()` and `repoContractSelectionsFor(changed)`. That function is `tierSelections(ByNameTestsFor(changed), TreeReadingTests())`. `ByNameTestsFor` adds the data-file rows (`datafiles.go:31-39`). `tierSelections` drops each test of an env-exclusive package (`internal/bridge`) that is not tree-reading. `Packages()` holds none of the three heavy packages. | `ship/repocontract.go:37-39`, `:41-58`, `:107-110`; `go/internal/repocontract/datafiles.go:23-39`; `go/internal/ciparity/envexclusive.go:18` |
| F21 | The key function `worktreeContentSHA` runs `git add -u` on the real index (`phase_bindings.go:156`). It then takes the ship tree on an index copy (`go/internal/shipmanifest/ship_tree.go:11-13`, `go/internal/treefence/fence.go:45-54`, `go/internal/gitexec/scratchindex.go:44-65`). It returns "" for an in-place worktree, an empty workspace, a failed `git add -u` and a failed ship tree (`phase_bindings.go:153-154`, `:158`, `:163`). `treefence.Take` is `write-tree` of the whole real index (`fence.go:63-75`). The self-check receipt uses it (`builder_selfcheck_receipt.go:59-62`). The two ids differ whenever the ship manifest excludes a path. | the files named in the row |
| F22 | `shipmanifest.Select` reads the tree with `status --porcelain -uall` and `check-ignore`. `shipmanifest.GitIn` adds `--no-optional-locks`, so `status` does not take the index lock. | `go/internal/shipmanifest/selection.go:35-48`, `:74-80` |
| F23 | A dead context degrades each of these floor steps. The pack branch passes through `FailOpen` (F3). The build-tag filter logs "go list failed" and is skipped. The list read at the base logs a WARN and "the floor list check did not run" or "judges the tree's list alone". The changed-path read falls back to the whole by-name set. | `repo_contract_floor.go:73-78`, `:83-90`; `build_floor_reviewer.go:227`; `floor_lists_regression.go:40`; `floor_lists_base.go:25`; `base_red_floor.go:44-51`; `phase_bindings_selfcheck.go:37-52` |
| F24 | A `ReviewResult` with `Approve` false enters the correction loop. | `resume.go:451`, `:487` |

*Implication:* the first idea of the console ("the floor tests only changed packages") was wrong. The defect is narrower. The pack is in the floor, but the floor treats "no answer" as "pass". Nothing records that the pack gave no answer, and T2a reads a literal.

## 3. The cause of the 1 to 2 ms runs

**R1** The WARN says "did not finish inside the 2m0s deadline", but a run of 1 ms cannot hit a 120 s deadline. The deadline that fired is not the one of the pack. `RepoContractJudge` makes `runCtx` as a child of the context that it receives (`repo_contract_floor.go:69`).

A child of a dead context starts dead. The branch at `:73` tests `errors.Is(runCtx.Err(), context.DeadlineExceeded)`. It cannot tell a pack deadline from a parent deadline. So the parent context of the floor had a deadline that had already passed.

**R2** The log shows that the whole floor ran on a dead context in these cases. Before each 1 ms line, the same lane shows `go list failed (context deadline exceeded)`, `read .apicover-enforce at the base ...: context deadline exceeded`, `git diff: exit -1, context deadline exceeded`, `git ls-files: exit -1, context deadline exceeded` and `verdict store: recorded 0 green package(s)` (`loop.log:1205-1218`, lane `cmd-loop-deadline-basis-test-times-out-under-load`). Every step degraded in the same way (F23).

**R3** One path gives the floor a context with a short deadline. The builder self-check runs `floor.Failures(...)` as a before-close check (`go/internal/core/builder_selfcheck.go:80-90`). The bridge runs that check in a goroutine under `context.WithTimeout(w.ctx, deadline)`, and it does not wait for the goroutine after the deadline (`go/internal/bridge/driver_tmux_wait_beforeclose.go:61-77`). The deadline is `intervalS`, which is 300 s by default (`go/internal/bridge/driver_tmux_repl.go:20`, `go/internal/bridge/stopreview.go:66-69`).

The self-check stage is `enforce` (`runtime/.evolve/policy.json:235-237`). The floor has a cover step of about 7 min (F9). So a before-close floor run passes its 300 s before the Tests tier starts. The pack then starts on a dead context and ends in 1 ms.

**R4** No other floor caller sets a deadline. The review of a finished phase uses the cycle context (`go/internal/core/contract_escalation.go:241-248`, `go/internal/core/resume.go:428`). A search of `go/internal/core` and `go/cmd/evolve` finds no `WithTimeout` on that path. So at the gate caller a dead context means that the cycle context ended, which means that the cycle is cancelled.

*Implication (synthesis):* the 11 short runs are most likely before-close runs of the builder self-check. The bridge drops their result (`builder_selfcheck.go:86`: a dead context returns no findings). They are not silent passes of the gate. The 16 long runs are. So wave 199 has 16 unjudged gate passes, not 27 (or 23).

A second effect follows. The before-close self-check never reaches the Tests tier. The live builder never sees a whole-tree guard in its own session. The fast tier in the Static tier changes that (D12).

**Not proved.** I did not trace each of the 11 lines to its caller. Step V1 in section 12 does: it adds the lock caller (`signalcenter.LockCallerBeforeClose` is already set at `builder_selfcheck.go:85`) to the WARN line. The design below does not depend on the answer. It gives a dead parent context its own cause (D6) and a floor-level rule (D14).

## 4. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1 | The 2800 class (a tree-reading guard in the fast set) is refused in the first floor round | the replay test of §9 is red before the change and green after |
| G2 | A timeout is never a pass in the fast tier. A dead context is never a pass at the gate caller. | 0 fast-tier runs that end unjudged and pass the floor at `enforce`; 0 gate approvals on a dead context |
| G3 | The T2a decision needs a recorded green, finished verdict of the whole pack for the audited tree | `would_skip=false` for each case of no receipt, stale tree, empty key, narrow selection, red and unjudged |
| G4 | The cost of the fast tier is small and bounded | 15 s typical, 60 s worst case per floor round, one try |
| G5 | Each result is recorded as green, red or unjudged, with a cause | one receipt per tier per round |

**Non-goals.** This plan does not change the 120 s deadline of the heavy tier (open question Q2). It does not change the ship gate, the commit gate or the composed re-check. It does not repair the cause of wave-199 host load. It does not decide the enforce date of T2a. It does not remove the overlap of the fast tier and the heavy tier (D5, Q7).

## 5. Candidate designs

Four designs. Each one answers F2 to F4 and F10 in a different way.

- **A. A fast tier.** A new tier in the Static tier runs the fast set. It has its own 60 s budget, one try and a recorded verdict, and it fails closed. A floor-level rule makes a dead context unjudged at the gate caller. The heavy tier and `FailOpen` stay as they are.
- **B. A longer deadline.** Raise `repoContractFloorDeadline` from 120 s to 600 s. Replace the `FailOpen` wrap with a judge that turns `PackDeadlineError` into a floor line.
- **C. A record only.** Keep the fail-open floor. Record the outcome of the pack (green, red or unjudged) as a receipt. T2a reads the receipt.
- **A+C.** Do A and C. T2a reads the receipt of the whole pack.

### 5.1 Knockout criteria

A design that fails a knockout cannot be the answer, whatever its score. The operator direction names these three.

| Id | Knockout | A | B | C | A+C |
|---|---|---|---|---|---|
| K1 | A red in the fast set is refused in the first Static tier, before the cover step | pass | fail: the pack runs after the 7 min cover step | fail | pass |
| K2 | A timeout of the fast tier is never a pass | pass | pass for the whole pack | fail: the floor still passes | pass |
| K3 | T2a needs a recorded green, finished verdict for the audited tree | fail: no receipt of the whole pack | fail: no receipt | pass | pass |

Only A+C passes all three.

K3 passes on paper. It delivers only as often as the heavy tier finishes. The heavy packages take 138.7 s serial against a 120 s deadline (F13). The pack receipt is then often unjudged, and T2a seldom skips. The enforce bar of §10 therefore measures the finish rate of the pack receipt, and Q2 is decided before the flip.

### 5.2 Scored criteria

Scale: 0 is bad and 3 is good. The scores are our judgment from the facts in the last column. One rule counts protected surface: the number of rows P1 to P9 of §8 that a design needs.

| Criterion | A | B | C | A+C | Basis |
|---|---|---|---|---|---|
| Cost per floor round | 3 | 0 | 3 | 3 | A: 14.8 s warm (F14). B: whole pack 280 s serial (F13), estimate 80 to 200 s in parallel. C: 0 s. |
| Protected surface | 2 | 3 | 2 | 1 | A: 6 rows (P1, P3, P4, P5, P8, P9). B: 1 file, 2 lines. C: 4 rows (P2, P6, P7, P8). A+C: 9 rows. |
| Robust under host load | 2 | 1 | 3 | 2 | B: a 600 s run on a host at load 40 holds the lane and still can time out. C adds no work. A has a 60 s budget and no retry, and the cold cost is unmeasured (F15). |
| Cost of a late red | 3 | 1 | 0 | 3 | A: a red returns before the 7 min cover step. B: a red returns after it. C: no change. |
| **Total of 12** | **10** | **5** | **8** | **9** | |

**Why A+C wins.** It is the only design that passes K1, K2 and K3. A alone scores 10 and leads the table, but it fails K3. T2a still reads a literal, because the fast tier does not cover the heavy packages.

C on top of A costs three more protected rows and no run time. B scores lowest. It spends 5 to 20 times the host time of A for the same catch (F13, F14), and it still returns after the cover step. C alone leaves the floor open.

**What changes our mind.** If the shadow wave shows a fast-tier unjudged rate above 5%, raise the budget (Q1) before enforce. If the cold-link cost is above 60 s on a quiet host, choose B for the fast tier only. If the finish rate of the pack receipt stays below the bar of §10, decide Q2 before the flip.

## 6. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Add the fast tier at the end of the Static tier. | F14, F9, F17 | Run it in the Tests tier: it then runs after the 7 min cover step (K1). |
| D2 | One try. The budget is 60 s, or the time that is left on the context if that is smaller. No retry. A run that ends on its own budget is unjudged at once, with the cause `deadline`. The next try is the correction turn of the builder. | F14, F15, R3, §11 | A retry after a timeout: a timeout means that the host is slow. The retry starts a second run at that moment (§11). A jittered retry: it spreads the load, but it adds work at the worst time. It also adds a random wait. A budget of 120 s: it is the number that failed. |
| D3 | At `enforce` the gate caller gets a floor line for an unjudged fast tier: "guards unjudged, rerun when the host is quiet". The line is never nil. | F3, K2 | Pass with a WARN: this is the defect. |
| D4 | The fast set is the pack's own selection, split by one predicate. `repocontract.HeavyPackage(pkg)` is true for the three heavy packages and for no other. The fast tier runs `Packages()` and each selection of `repoContractSelectionsFor(changed)` that the predicate refuses. The heavy set is the rest. There is no second membership list. | F20, F18 | A fast set of `TreeReadingTests()` minus the heavy packages (round 1): it misses the data-file rows and the env-exclusive filter. The fast tier then skips the guards of 20 or more fast packages, and the two rules drift. |
| D5 | Two receipts. The `fast` receipt covers `Packages()` and the fast part of the selection. The `pack` receipt covers `Packages()` and the whole selection. The two overlap: the pack still runs the fast part. T2a reads the `pack` receipt only (D9). | F3, F4, F10, F20 | One receipt for the fast tier only: it does not cover the heavy packages. T2a needs both receipts: the `pack` receipt is a superset of the `fast` receipt, so the second read adds no proof. Remove the fast part from the pack: it is a protected edit of `phases/ship/repocontract.go` (Q7). |
| D6 | A dead parent context is its own cause, `parent_ended`. The fast tier does not start the pack, and it emits no floor line of its own. The refusal belongs to the floor-level rule (D14). The WARN does not claim a pack deadline. | R1 to R3, F23 | A floor line from the tier: the before-close caller drops it, and the gate caller already refuses by D14. Keep the one deadline message: it hides the cause. |
| D7 | The heavy tier keeps 120 s and `FailOpen` for the floor line. Its `pack` receipt says `unjudged` on a deadline or a pack error. | F16, F13 | Fail it closed now: the heavy packages take 138.7 s serial (F13). That is above the deadline, so the floor refuses most lanes. |
| D8 | T2a gets a third input to `Decide`: the guard verdict of the audited tree. The type has three values, and the zero value is `GuardUnjudged`. | F10 to F12 | Reuse the boolean `textProof`: it hides a second rule in a name that means "the text proof". |
| D9 | T2a needs one receipt: the `pack` receipt. It must be green. Its cause must be empty. Its tree key must be valid and equal to `tree0`. Its selection digest must equal the digest of the selection that the pack runs for the same changed paths. A `pack` receipt of outcome `unjudged` with the cause `not_run` is never green. | F10, F11, F20 | The fast tier only: it does not cover the heavy packages that the composed `test` gate runs. A bare "green" flag: a pack that ran a narrow selection then counts as the whole pack. |
| D10 | The receipt key is a typed value, `TreeKey`. Its constructor refuses an empty id. Its comparison returns false when either side is the zero value, so the zero value matches nothing, not even itself. The id comes from one new read-only function, `ReceiptTreeKey`. It calls `shipmanifest.TakeShipTree` with `shipmanifest.GitIn` and runs no `git add -u`. | F21, F22 | `worktreeContentSHA` as it is: it stages the index of the builder. `treefence.Take`: it gives another id than the audit binds (F21). A string key: `""` equals `""` and matches. |
| D11 | New stage key `gates.floor_guard_tier.stage`, default `shadow`. | the stage model | Ship at `enforce` at once: the cold cost is unmeasured (F15). |
| D12 | The receipt key is taken before the run and again after it. If the two ids differ, or either is empty, the outcome is `unjudged` with the cause `tree_moved` or `no_key`. Every caller can write a receipt, because the key binds the receipt to the tree that it judged. The before-close caller runs the fast tier when 60 s or more of its window are left. Otherwise the tier does not run, and the receipt says `unjudged` with the cause `window`. At the before-close caller an unjudged fast tier gives no finding. | F17, R3, F21 | Take the key after the run only: the builder can edit during the run (the bridge abandons the goroutine, R3). The receipt then labels an unjudged tree green. No receipt from the before-close caller: it adds a caller test and no safety, because a key mismatch already gives no skip. A finding for an unjudged tier at the before-close caller: the builder cannot act on host load. |
| D13 | The `fast` and `pack` receipts record the selection of the run as a digest. `phases/ship` owns the function `PackSelectionDigest(changed)`. It hashes `Packages()` and `repoContractSelectionsFor(changed)`. The wiring injects it into `core`, as it injects the pack function. | F20 | Compare the `changed` list: two different lists can give one selection, and a new rule in `ByNameTestsFor` does not change the comparison. |
| D14 | `BuildHandoffFloor.Review` returns "unjudged" when the context is dead at the end of the floor and no check named a failure. The result has `Approve` false. The floor lines of a red stay as they are. `Failures`, which the before-close caller uses, does not change. | F23, F24, R4 | A rule in each step (go list, git diff, git ls-files, the pack): there are four fail-open sites and one exit. A new step needs its own rule. A rule in `Failures`: it also covers the before-close caller, whose result the bridge drops. |

## 7. Components

| Id | Component | File (new files are not protected) | Red test first |
|---|---|---|---|
| C1 | `HeavyPackage(pkg)`: the one closed list of the three heavy packages | `go/internal/repocontract/heavy.go` (new) | T9 |
| C2 | `FastSelections(changed)` and `HeavySelections(changed)`: the two parts of `repoContractSelectionsFor(changed)`. `RunRepoContractFastPack`. `PackSelectionDigest(changed)`. `runRecordedPack` is at `repocontract.go:141`. | `go/internal/phases/ship/repocontract_fast.go` (new). The file `repocontract.go` of the same package stays untouched. | T1, T9 |
| C3 | `FastGuardFloorChecks`: budget, the parent-context rule, the window rule, the stage, the line, the receipt, the key before and after | `go/internal/core/fast_guard_floor.go` (new) | T1 to T4, T11, T12 |
| C4 | `RecordedRepoContractFloorChecks`: wraps the pack function, not the floor line. It builds `RepoContractFloorJudge` over a function that notes if the pack ran, and what it returned. It writes the `pack` receipt from `in.Worktree`, `in.Workspace` and `in.ProjectRoot`. It keeps `FailOpen` and the floor lines of the judge. | `go/internal/core/floor_pack_record.go` (new) | T5, T11 |
| C5 | The receipt: write, read and the `GuardsGreenOn(tree0)` reader. `TreeKey`. `ReceiptTreeKey`. | `go/internal/core/floor_pack_receipt.go` and `floor_tree_key.go` (new) | T6b, T7, T7b |
| C6 | The third input of `Decide`, the type `GuardVerdict` and the field `Decision.Guards` | `go/internal/treeidentity/scope.go` and `guards.go` (protected) | T6 |
| C7 | The call: replace the literal `true` with the reader (`identical_rebase_decision.go:44`). The caller passes the workspace of the cycle (`cr.cs.WorkspacePath`). | `go/internal/core/identical_rebase_decision.go` (not protected) | T7 |
| C8a | The stage key: the policy field, the default and the parse | `go/internal/policy/routing_gates.go`, `go/internal/config/policy_stages.go`, `config.go` (not protected) | T10 |
| C8b | The stage key in the typed list and the registry seeds | `go/internal/policy/stage_keys.go`, `go/internal/gateregistry/seed_stages.go` and `seed_floors.go` (protected: P4, P5) | T10 |
| C9 | The pre-start rule: a dead parent gives `parent_ended`, not a pack deadline | in C3 and C4. The judge in `repo_contract_floor.go` stays untouched. | T3 |
| C10 | The floor-level rule of D14: `floorUnjudged(err)` and the check in `Review` | `go/internal/core/floor_unjudged.go` (new) and `build_handoff_floor.go` (protected: P9) | T3b |
| C11 | The caller read: `verifylock.CallerOf(ctx)` reads the tag that `WithCaller` writes (`go/internal/verifylock/observer_measure.go:21-25`). C3 uses it to tell the before-close caller from the gate caller. | `go/internal/verifylock/caller.go` (new) | T12 |
| C12 | The registry entries and the wiring (§8) | protected | T10 |

C9 sits in the new files because `repo_contract_floor.go` is protected. C4 wraps at the judge, because the pack function has no workspace and the key needs one. The wrapper checks `ctx.Err()` before it calls the judge. The judge still prints its old WARN, so one wording fix in `repo_contract_floor.go:112-114` is a follow-up that needs the operator (Q3).

**One home for the selection.** The fast tier, the heavy part and the whole pack all derive from `repoContractSelectionsFor(changed)`. The only new list is `HeavyPackage`. A change to `tierSelections`, `ByNameTestsFor` or `TreeReadingTests()` moves the fast tier, the heavy part and the pack together. T9 fails if the two parts stop being a partition of that function.

## 8. The protected lines

The manifest matches by substring of the path (`go/internal/guards/integrity_surface.go`). A directory fragment covers each new file inside it. I checked each path of this plan against all fragments. The minimum set is below. One row is one edit.

| # | File and line (fragment line) | Old | New |
|---|---|---|---|
| P1 | `go/cmd/evolve/cmd_cycle_config.go:52` (fragment `:135`) | `return append(out, core.DerivedFloorChecks(derivedRunner)(ctx, in)...)` | `out = append(out, core.DerivedFloorChecks(derivedRunner)(ctx, in)...)` and then `return append(out, core.FastGuardFloorChecks(repoContractFastPack)(ctx, in)...)` |
| P2 | the same file, `:57` | `return append(out, core.RepoContractFloorChecks(repoContractPack)(ctx, in)...)` | `return append(out, core.RecordedRepoContractFloorChecks(repoContractPack, ship.PackSelectionDigest)(ctx, in)...)` |
| P3 | the same file, after `:68` | none | `var repoContractFastPack core.RepoContractPackFn = ship.RunRepoContractFastPack` |
| P4 | `go/internal/policy/stage_keys.go`, after `:218` (fragment `:279`) | none | `"gates.floor_guard_tier.stage": plainStage(func(p Policy) string { return p.GatesConfig().FloorGuardTierStage }),` |
| P5 | `go/internal/gateregistry/seed_stages.go`, next to `:158-159`, and `seed_floors.go`, next to `:20-24` (fragment `:275`) | none | one stage seed for the new key and one floor entry `fast-guard-floor` |
| P6 | `go/internal/treeidentity/scope.go:51` and `:54` (fragment `:61`) | `func Decide(proof Proof, textProof bool) Decision {` and `WouldSkip: textProof && proof.Result == ProofIdentical && scope.Result == ScopeCovered,` | `func Decide(proof Proof, textProof bool, guards GuardVerdict) Decision {` and `WouldSkip: textProof && guards == GuardGreen && proof.Result == ProofIdentical && scope.Result == ScopeCovered,` |
| P7 | the new file `go/internal/treeidentity/guards.go` (the directory is protected) | none | the type `GuardVerdict` (`GuardUnjudged` as the zero value, `GuardGreen`, `GuardRed`) |
| P8 | `.evolve/policy.json` (fragment `:55`), at the flip only | no key (default `shadow`) | `gates.floor_guard_tier.stage: "enforce"` |
| P9 | `go/internal/core/build_handoff_floor.go:73` (fragment `:201`) | `return floorRejection(f.Failures(ctx, in), in.Protected)` | `failures := f.Failures(ctx, in)`, then `if len(failures) == 0 && ctx.Err() != nil { return floorUnjudged(ctx.Err()) }`, then `return floorRejection(failures, in.Protected)` |

Unprotected, no operator packet: C1 to C5, C7, C8a, C11 and the new file of C10. `repo_contract_floor.go` (`:293`), `base_red_floor.go` (`:292`), `repocontract.go` (`:294`), `datafiles.go` (`:295`) and `phases/ship/repocontract.go` (`:300`) stay untouched. `phase_bindings.go` (`:64`) stays untouched too: C5 adds `ReceiptTreeKey` beside it and does not extract from it. That is the reason for D4, D7 and D10. The edit that 2798 needed (`repocontract.go:148`) is not part of this plan.

P1 to P7 and P9 need the operator at the build step. P8 needs the operator at the flip.

*Implication:* the plan reaches its goals with 9 protected edits. P5 is two lines in two files of one fragment, and P6 is two lines. The other rows are one line or one entry. It avoids the 3 files that B needs to change in a deeper way.

## 9. Tests, red first

Each test fails before the change for the right reason: an assertion on the missing behavior, not a compile error. A fake `RepoContractPackFn` that blocks until `ctx.Done()` is the only mock. It stands for a subprocess. Tests that need a tree use a real scratch git repository, not a mock of `git`.

| Id | Test | Package | The intent that it probes |
|---|---|---|---|
| T1 | A fast pack that always blocks gives a floor line at `enforce` for the gate caller. The line says "guards unjudged". It is never nil. The pack function is called once. | `core` | a timed-out pack is never a pass, and there is no retry |
| T2 | The first run times out. The fake returns green on a second call. The result is unjudged with the cause `deadline` and `tries=1`. The fake saw one call. | `core` | D2: no second run when the host is slow |
| T3 | The parent context is dead before the call. The pack function is not called. The cause is `parent_ended`. The message does not name a pack deadline. The tier returns no line. | `core` | the 1 to 2 ms case |
| T3b | `BuildHandoffFloor.Review` with a stub check that returns no line, on a context that ends during the check, gives `Approve` false and the reason "unjudged". With a live context it gives `Approve` true. A dead context and a check that names a failure keep the failure line. `Failures` on a dead context returns the lines unchanged. Deleting the `ctx.Err()` test must fail the first case. The build brief pins the correction loop (`resume.go:451`, F24). | `core` | no step of the floor can turn a dead context into an approval |
| T4 | At `shadow`, the same timeout gives no floor line, one signal with `would_refuse=true` and a receipt. | `core` | shadow changes no outcome |
| T5 | `RecordedRepoContractFloorChecks`: a red gives `red`. A deadline gives `unjudged` with cause `deadline`, and a `PackExitError` gives cause `error`. A clean run gives `green` and the selection digest. A run that did not start (`PackRuns` false, or an empty worktree) gives `unjudged` with cause `not_run`. A keyless worktree gives cause `no_key`; the floor lines stay as before. | `core` | the heavy tier records the truth and the floor line stays |
| T6 | `Decide` with an identical, covered proof gives `WouldSkip=false` for the zero value, `GuardUnjudged` and `GuardRed`. It gives `true` only for `GuardGreen`. A mutation probe that flips `==` to `!=` must fail it. | `treeidentity` | T2a never skips on an unjudged or red tree |
| T6b | `TreeKey`: the constructor refuses `""`. The zero value does not match the zero value, and does not match a valid key. Two equal valid keys match. A mutation probe that drops the zero test must fail it. | `core` | an empty key never matches |
| T7 | `identicalRebaseCase` gives `would_skip=false` for each of these cases. They are: no receipt, a stale tree, an `unjudged` receipt, a `red` receipt, an empty key on both sides and a narrow selection digest. A green `pack` receipt for `tree0` gives `true`. The test computes `tree0` with `ReceiptTreeKey` on a scratch repository, not with a literal. A key mismatch then cannot pass unseen. | `core` | the reader, the key and the selection |
| T7b | `ReceiptTreeKey` on a scratch repository with a modified, a deleted and an untracked file. The output of `git ls-files -s` and of `git diff --cached` is the same before and after the call. The id equals the id of `worktreeContentSHA` for the same repository. | `core` | D10: the key is read-only, and it agrees with the audit key on a fixture |
| T8 | The 2800 replay, in two layers. Layer 1: a fake pack returns the real red names of `ship-error.json` (`committedset.TestPinFileRefs_...` and `cycleoutcome.TestLaneScopeProjection_SingleWireShapeDeclaration`). The Static tier refuses it. A T2a case with a `red` receipt gives `would_skip=false`. Layer 2: one real run of the `cycleoutcome` guard on a scratch tree with a second `json:"todo_ids"` declaration. It stays only if the guard finds a scratch root (Q4). | `core`, `cycleoutcome` | the escape of wave 199 cannot happen again |
| T9 | Take three `changed` inputs: `UnknownChange()`, one `.go` path and one non-`.go` path. For each, `FastSelections` and `HeavySelections` are disjoint and their union equals `repoContractSelectionsFor(changed)`. `HeavySelections` holds only the three heavy packages. The fast part holds a data-file row of a fast package, and no non-tree test of an env-exclusive package. A mutation probe that swaps `tierSelections` for `TreeReadingTests()` in the fast tier must fail it. | `repocontract`, `ship` | one selection rule and no drift |
| T10 | The registry tests accept the new stage seed and the floor entry. The stage key parses and defaults to `shadow`. | `gateregistry`, `policy`, `config` | the stage model |
| T11 | A fake pack that edits a tracked file of the scratch worktree while it runs. The `fast` receipt and the `pack` receipt are both `unjudged` with the cause `tree_moved`. The floor result of the judge is the same as before. | `core` | a verdict binds to the tree that it judged |
| T12 | A context with the before-close caller and a deadline of 30 s: the fast pack is not called. The receipt says `unjudged` with the cause `window`. The tier returns no line. With a deadline of 300 s the pack runs, and an unjudged result gives no line. With the gate caller, the same result gives the line. | `core`, `verifylock` | the 300 s window and the caller rule |

All new code is under 100% line cover of the touched functions. Run the whole `cmd/evolve` suite and the derived checks that the gate runs before the hand-off.

## 10. Stage and order

The stage key `gates.floor_guard_tier.stage` follows the shadow-stage contract.

| Stage | The fast tier | The before-close caller | The T2a input |
|---|---|---|---|
| `shadow` (default) | runs, writes the receipt, emits a signal with `would_refuse`. The floor outcome does not change. | runs when 60 s are left. It gives no finding. | The decision record gains a `guards` field. `would_skip` uses it from the first build. T2a is already in shadow (`go/internal/config/config.go:106`, `go/internal/policy/routing_gates.go:157`). |
| `enforce` | refuses on `red`, and on `unjudged` after its one try, at the gate caller. | runs when 60 s are left. A `red` is a finding. An `unjudged` result is a receipt and no finding. | unchanged |

The rule of D14 is not behind the stage key. It refuses only a floor that no check can judge, so it needs no shadow.

**Decision version.** The edit of P6 changes the closure of the decider, so the decision version of the shadow contract changes (contract E4, `shadow-stage-contract.md:143`). The log then tells the old `would_skip` from the new one. The decision record needs no extra version field.

**The enforce bar (proposal, the operator decides):** one full wave at `shadow`, at least 20 fast-tier receipts, and all of these.

1. The unjudged rate of the fast tier is at most 5%. With no retry, this rate is the first-try rate.
2. The p95 of the fast-tier elapsed time is at most 40 s.
3. The fast tier names each red that the full pack names for the fast set (0 misses).
4. The 2800 replay is green.
5. The finish rate of the `pack` receipt (green or red, not unjudged) is at least 80% (proposal). Below it, T2a seldom skips, and Q2 is decided before the flip.
6. The share of fast-tier runs that the window rule skipped at the before-close caller is reported. It has no bar.

**Order.**

1. V1: add the caller to the pack WARN (§3). It is a single unprotected edit that settles R3.
2. C1, C2, C3, C8a, C9 and C11, red first, at `shadow`. The operator approves P1, P3, P4 and P5 as one packet.
3. C4 and C5 with P2: the receipts for both tiers.
4. C10 with P9: the floor-level rule. It is independent of the stage.
5. C6 and C7 with P6 and P7: the T2a input. The reason for this order: T2a needs the receipts of step 3.
6. One shadow wave. Read the receipts. Check the bar.
7. P8: the flip, at a boundary, by the operator.

The build waits for the 200 boundary, as the operator set at 09:34Z.

## 11. Cost per floor and the cold-cache risk

| Item | Typical | Worst case | Source |
|---|---|---|---|
| Fast tier, one round, one try | 15 s | 60 s, then unjudged | F14 measured, D2 |
| Receipts and the key (twice) | under 0.2 s | under 2 s (two `status` reads, two index copies and two tree writes) | estimate: the audit key does the same work once |
| Heavy tier | unchanged, up to 120 s. It now re-runs the fast part (D5), so add about 15 s inside that run. | 120 s, then unjudged | F2, F14 |
| Before-close caller | the same 15 s, taken from the 300 s window | 60 s of the 300 s, or no run when less than 60 s are left | D12, R3 |
| Saved on a red of the fast set | the cover step of about 7 min and the whole Tests tier | none | F9 |

**The load feedback.** A slow host is the case where a retry hurts. The load of a run does not fall when the host is slow. The run takes longer, and a second run adds to that load. 11 lanes then start a second wave together, because their first runs hit the 60 s budget together.

| Policy | 11 lanes, host healthy | 11 lanes, host slow (each run hits its budget) |
|---|---|---|
| Round 1 design: one retry | 11 x 15 s = 165 lane-seconds | 11 x 2 x 60 s = 1320 lane-seconds, the second half starting at the slowest moment |
| Round 2 design: one try, no retry | 11 x 15 s = 165 lane-seconds | 11 x 60 s = 660 lane-seconds, then 0 until each builder acts on the line |

These are estimates. The next try starts when the builder reads the line and ends its correction turn. That time is not measured, but it is minutes, so the lanes do not start their next runs together. The number of floor rounds per lane is not measured either.

**The before-close window.** The bridge gives the before-close check 300 s (R3). The fast tier takes at most 60 s of it, and it does not run when less than 60 s are left (D12). The cover step of about 7 min stays outside the window, as it does today.

**Cold-cache risk.** The 14.8 s is warm (F14). A lane worktree links its changed packages afresh, and `go test -count=1` links each test binary on every run. The cold number is unknown (F15). The design bounds the risk in three ways.

1. By construction: one run never lasts longer than 60 s.
2. By the shadow wave: the receipt records `elapsed_ms` in every round. The wave gives the p50, p95 and maximum. A cold floor on a quiet host is one more measured case in the same wave.
3. By the enforce bar (§10): the unjudged rate and the p95 decide the flip.

A residual risk stays: a loaded host can give an unjudged result for a lane with a correct tree. The cost is one floor round, with a clear line that says "rerun when the host is quiet". That cost is the price of "a timeout is never a pass". The quiet-host rule for the critical path applies: the operator can hold the lock while a floor re-check holds the wave close.

## 12. Verification

| Step | Check | Before | After |
|---|---|---|---|
| V1 | The WARN names its caller. Count the 11 short runs by caller in the next wave. | caller unknown | each short run has a caller |
| V2 | The 2800 replay (T8) | red | green |
| V3 | Shadow wave: receipts per round, unjudged rate, p95 elapsed, finish rate of the `pack` receipt, fast-tier runs that the window rule skipped | no data | the bar of §10 |
| V4 | T2a: decisions with `would_skip=true` and a red re-check | 1 in wave 199 | 0 |
| V5 | The gate-quality unjudged passes in the build floor log | 16 in wave 199 for the heavy and fast sets together | 0 for the fast set; the heavy set is counted by its receipts |
| V6 | Gate approvals on a dead context (T3b) | possible: 3 fail-open sites in F23 | 0 |

## 13. Risks

| Risk | Control |
|---|---|
| A loaded host gives a false unjudged result and refuses a correct lane | the budget of 60 s, the shadow bar on the unjudged rate, the clear line, and no retry that adds load |
| The heavy tier is unjudged in most rounds, so T2a seldom skips | the heavy tier takes 138.7 s serial and the deadline is 120 s (F13). The receipts count it. The bar of §10 measures the finish rate. Q2 decides a longer deadline for that tier only. |
| The receipt key does not equal the audit tree, so T2a never skips | D10 chooses a key that takes the audit's ship tree without the index write. T7b pins equality on a fixture. A wrong key is safe: no skip. |
| The tree changes while the pack runs | D12 takes the key before and after. T11 pins it. |
| The pack ran a narrower selection than the composed gate | D13 and D9 compare the selection digest. T7 pins it. |
| The new stage key breaks a registry or ratchet test | T10, and the registry tests run in the build brief |
| The before-close run wastes host time after its deadline | V1 measures it. The follow-up is outside this plan (Q5). The key check keeps its receipt safe. |
| A change to a protected line by a lane | each of P1 to P9 goes through the operator packet |

## 14. Limits

- The fast tier judges the fast part of the selection. A red in the three heavy packages is still found at 120 s or later, at the ship gate.
- A passing fast tier does not prove the whole tree is green. It proves that the guards of the fast set are green on that tree.
- The heavy tier still passes unjudged at the floor (D7). The title claim holds for the fast tier and for T2a. It does not hold for the floor line of the heavy tier. The `pack` receipt records the gap, and T2a never skips on it.
- A receipt proves a verdict for one tree and one selection. A change after the receipt gives a stale key and no skip.
- The floor-level rule (D14) covers a dead context at the end of the floor. It does not make a step succeed. A step that degrades on a live context (for example a `go list` that fails for another reason) still logs a WARN and goes on.
- No test here proves the cold cost. Only the shadow wave does.
- This plan does not remove `FailOpen` from the heavy tier (D7).

## 15. Open questions

| Id | Question | Default if the operator does not answer |
|---|---|---|
| Q1 | Is the budget of 60 s right for a cold link? | keep 60 s. Read the shadow wave. |
| Q2 | Raise the heavy deadline to 300 s, with fail closed for that tier only? It is one protected constant (`repo_contract_floor.go:17`). Decide before the flip, from the finish rate of the `pack` receipt in the shadow wave. | keep 120 s |
| Q3 | Fix the wording of `PackDeadlineError` (`repo_contract_floor.go:112-114`) so it does not claim a pack deadline for a dead parent? | do it with the next protected packet |
| Q4 | Can the `cycleoutcome` guard find a scratch tree for test T8, layer 2? | keep layer 1 only |
| Q5 | Stop the abandoned before-close floor run after its deadline (`driver_tmux_wait_beforeclose.go:61-77`)? It is a bridge change outside this plan. The receipt is safe without it (D12). | file as a separate item |
| Q6 | Does the T2a bar of 70 decisions restart for decisions that use the new input? The decision version tells the two apart (§10). | yes: the input changes what the decision means |
| Q7 | Remove the fast part from the pack, so that it runs once? It needs a protected edit of `phases/ship/repocontract.go`. It saves about 15 s inside the heavy tier. | no: keep the overlap until the shadow wave shows the cost |

Round 1 held a question Q3 on the two tree digests. It is closed as a fact (F21): the two ids differ by construction, and D10 names the key.

## 16. Review findings and their fixes

| Finding | Severity | Fix |
|---|---|---|
| arch F-1: the fast set is a second selection rule | CRITICAL | D4, F20, C1, C2, T9 |
| arch F-2: a receipt keyed after the run | HIGH | D12, T11 |
| arch F-3 and cr MAJOR: an empty key matches | HIGH | D10, T6b, T7 |
| arch F-4: the key writes the index | HIGH | D10, F21, F22, T7b |
| cr MAJOR: the full-pack receipt is undefined | MAJOR | D5, D9, D13, T5, T7 |
| cr MAJOR: a dead parent at the gate caller | MAJOR | D6, D14, F23, P9, T3, T3b |
| cr MAJOR: the cost model and the retry | MAJOR | D2, D12, §11, T2, T12 |
| arch F-5: the digests differ (Q3) | MEDIUM | F21, §15 |
| arch F-6 and docs: the shared Static tier at `enforce` | MEDIUM | D12, §10, T12 |
| arch F-7 and docs: scope of the receipt, key owner | MEDIUM | D13, C4, T5, T7 |
| docs: the headline holds for the fast tier only | MEDIUM | title, §5.1 K3, §14, bar item 5 |
| docs: the `parent_ended` rule | MEDIUM | D6, D14, T3 |
| docs: the before-close cost is missing | MEDIUM | §11, V3, bar item 6 |
| cr MINOR and docs: the heavy list has no home | MINOR | D4, C1 |
| arch F-8, cr MINOR, docs: the protected count | LOW | §5.2 rule, §8 |
| cr MINOR and docs: K3 is weak | MINOR | §5.1, §10 bar item 5 |
| docs: C8 is split | LOW | C8a and C8b |
| docs: the old and the new `would_skip` | LOW | §10 decision version, Q6 |
| arch F-9: the index row exists twice | LOW | no action: it is a projection |
