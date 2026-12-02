# Throughput T0: the measurement base that each later component of the 10x plan cites

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T0 (PR #1967, not yet on `main`) · research: `docs/research/pipeline-throughput-10x-2026-11.md` (PR #1967) · ADR: none, because T0 changes no decision (D18) · inbox item: `throughput-t0-measurement-base`.
> Related design: ADR-0177 and `docs/architecture/local-first-integration.md` (proposed, branch `cl/local-first-integration`, not yet on `main`).
> This file is the spec of record for the T0 signals, the T0 reader and the `base` object of `evolve wave latency`. The plan holds the order of the components and the decision rules that read T0. The inbox item holds the first acceptance text, and section 12 lists where this spec departs from it.
>
> Revision of 2026-12-01: the critic review failed the first draft. This revision answers each finding. Section 12.2 lists the findings that it answers in a different way, with the evidence.
>
> Round 3 of 2026-12-01: the second review failed the spec with three HIGH findings. This round fixes them:
>
> - the floor marker after the verify-lock FIFO change (F23);
> - the cause of a `go test` timeout (F6, D20);
> - the `identical-tree` lines of T2a (F16).
>
> Section 12.3 lists the findings of that review that stay open.
>
> Each slice lands as one landing unit through the local landing of ADR-0177. GitHub receives only official releases, and no wave pushes.
>
> **Terms used throughout:**
>
> - **Ship window:** the serialized lease that a lane holds to rebase, re-check and land (`go/internal/shipwindow/`).
> - **Holder:** the code that takes the ship window. The ship phase is one holder. Ship recovery in the orchestrator is the other.
> - **Wait, hold:** the wait is the time from the request for the window to the result. The hold is the time from the grant to the release.
> - **Composed verify:** one run of the composed-tree gate set on a lane worktree after a rebase onto a moved `main`.
> - **T:** the duration of the gate set of one composed verify.
> - **p_int:** the share of changes that are green on their own base and red on the composed tree (D7).
> - **Floor:** the build-floor test run of a lane, after build. **Scan:** the test run of the ship phase before the landing.
> - **Rusage:** the resource record that the kernel returns for a process when its parent waits for it.
> - **Marker:** a record that the pipeline writes today when a step runs. It is the denominator of coverage.
> - **Coverage:** the share of the markers of a step in a wave that a T0 line matches (section 6.1).
> - **Citable:** a measure that a later shadow is allowed to cite: its coverage meets the bar and its checks pass.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Shadow, citation and the enforce bar](#6-shadow-citation-and-the-enforce-bar)
7. [Rollback](#7-rollback)
8. [Red-first acceptance tests](#8-red-first-acceptance-tests)
9. [Build slices](#9-build-slices)
10. [Guards](#10-guards)
11. [Limits](#11-limits)
12. [Open questions](#12-open-questions)

## 1. Request

The operator approved the 10x plan on 2026-11-30 (plan, section 10). On 2026-12-01 the operator asked: "Did we full speed working on 10x latency improvement". The plan puts T0 first: "Each later rule needs a number from T0" (plan, section 7).

The inbox item states the gap: "Each later decision of the 10x plan waits on a number the pipeline does not record today". T0 records these numbers. It changes no gate, no admission and no ship decision.

## 2. Goals

| Goal | Measure | Target | Consumer |
|---|---|---|---|
| G1 | The ship-window wait and hold of each cycle | One signal at each grant and at each release, from both holders | T2a, T2b |
| G2 | T and the outcome of each composed verify | One signal for each composed verify, with its duration and its class | T2a, T2b |
| G3 | p_int of a wave | Red changes over green plus red changes, with n | T2b (plan Q1 rule) |
| G4 | CPU-seconds and peak RSS of each `go test` process of the floor and of the scan | One signal for each process, with its step | T1 |
| G5 | The reason that each package result is not cacheable | Counts by reason in the tally of the scan and of the floor | T3a, T3b |
| G6 | Idle slot-hours by cause, the host load and the model burn per ship | Derived from current records, with no new signal | T5a, T1, plan Q2 |
| G7 | One verb that reads each measure | `evolve wave latency --json` gives each measure with `n`, `coverage` and `citable` | Every later shadow |

The order of the goals is the order of the build slices (section 9). G1 comes first, because it is the first red test of the plan (plan, section 6.1).

## 3. The problem, with measured evidence

Each finding has its source. "Synthesis" marks our inference.

**F1** The ship window has no signal for its grant or its release. The ship holder writes a log line only when the grant or the release fails (`go/internal/phases/ship/shipwindow_lease.go:19-33`). The only window codes are the two break codes of F2. Research F2.2 rebuilt a queue wait of 11.90 h from log lines. Research F2.4 gives an error of up to 17 minutes for each event (median 28 s, p90 9.4 min, n = 38).
*Implication:* the wait must come from a timestamped signal at the source.

**F2** Two holders take the window. Ship recovery in the orchestrator takes it first (`go/internal/core/shipwindow_hold.go:31-43`), from `ship_recovery.go:45` and `ship_recovery_debugger.go:34`. The ship phase then sees the lease as held and does not take it again (`shipwindow_lease.go:20`). Each holder registers its own break code: `SHIP_WINDOW_LEASE_BROKEN` and `ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN` (`shipwindow_hold.go:13-17`).
*Implication:* a signal in the ship phase alone misses each wait of a recovery, and the recovery is where the queue wait of F1 happens.

**F3** The `shipwindow` package already holds both clocks. `Acquire` stamps the ticket with `o.Now()` (`go/internal/shipwindow/shipwindow.go:120`). The heartbeat stores `acquiredAt` at the grant (`go/internal/shipwindow/heartbeat.go:39`, `:47`). The package reports events through callbacks in `Options`: `OnStaleBreak` and `OnLost` (`shipwindow.go:43`, `:46`).
*Implication:* the wait and the hold can come from one clock in one package, through the callback pattern that exists.

**F4** One function runs each composed verify: `runGateSet` (`go/internal/core/composition_carryforward.go:34-38`). It has two callers: `gatesOnIntactTree` (`identity_carry_forward.go:97`), which `identityCarryForward` calls, and `runComposedGates` (`composition_carryforward.go:77`), which `scopedMergeCarryForward` calls (`:185`). A green verify writes a `composition-verdict` ledger line, which has no duration field (`go/internal/adapters/ledger/composition.go:139-157`). The ledger writer refuses a red verdict (`composition.go:223-225`).
*Implication:* the ledger shows only greens, so a p_int from the ledger is 0 by construction.

**F5** A red composed verify emits `ORCHESTRATOR_COMPOSED_GATE_DECLINED`, with no duration (`composition_carryforward.go:51-55`). When the red is red on `main` too, `parkComposedRed` parks the lane and returns before that signal (`composition_carryforward.go:41-43`, `composed_gate_attribution.go:45-57`).
*Implication:* the outcome of a verify has more than one red class. Only a red that the change owns belongs in p_int.

**F6** Wave 194 (cycles 2687 to 2721) holds 13 `composition-verdict` lines, all with the method `identical-rebase` (a count of `.evolve/ledger.jsonl`, 2026-12-01). The run dirs of the same cycles hold 4 `ORCHESTRATOR_COMPOSED_GATE_DECLINED` signals, all from `identityCarryForward`:

| Cycle | Time (UTC) | Red gates |
|---|---|---|
| 2688 | 2026-11-28T20:16:41Z | `test`, `apicover` |
| 2707 | 2026-11-29T11:59:44Z | `test`, `apicover` |
| 2707 | 2026-11-29T19:29:53Z | `test` |
| 2710 | 2026-11-29T10:18:26Z | `test` |

The 17 verifies fall in 13 cycles, and 3 of those cycles had a red. Cycle 2688 had a green after its red (23:11:52Z), but cycle 2707 had its two greens (06:32:30Z, 08:07:44Z) before its two reds.

The four declines hold six red gates. One of them is a `go test` timeout: the `apicover` gate of cycle 2707 at 11:59:44Z.

- Its tail holds a goroutine dump (`created by testing.(*T).Run … testing.go:2260`), then `FAIL …/internal/cli/gccmd 601.596s` and `make: *** [apicover-enforce] Error 1`.
- The default `-timeout` of `go test` is 10 minutes (`go help testflag`). The `apicover-enforce` recipe passes no `-timeout` (`go/Makefile:294`).
- The tail keeps only 20 lines (`cmd_composition_wiring.go:151`). So it holds the dump, and not the line `panic: test timed out after`.

The tails of the other five red gates end with `make: *** [test] Error 1` or `make: *** [apicover-enforce] Error 1`, and they show no timeout. A tail of 20 lines cannot prove that no timeout occurred.
*Implication:* a hand count gives p_int = 3 / 13 for each change, about 0.23, and 4 / 17 for each verify. It has no attribution and no flake check, and it falls in the band from 0.1 to 0.3 of the merge-mode rule (plan, section 5). A timeout exits like a red of the change, so the cause of a red gate must come from the runner (D20). Synthesis.

**F7** The integration stage runs no composed verify in shadow. `ShadowActor.Flush` composes the members and runs no test (`go/internal/integration/shadow_actor.go:72-94`). `BatchTest.Check` returns at once unless the stage is enforce (`go/internal/integration/batchtest.go:79-81`). The integration record holds the branch, the tip, the members and the epoch, and no verify (`go/internal/integration/record.go:25-35`).
*Implication:* in shadow, the integration stage has no T and no p_int to record.

**F8** The cover pass of the floor runs `go test` directly (`go/internal/core/build_floor_reviewer.go:401-409`), with `-count=1` (`build_floor_reviewer.go:296`). No Go code outside tests sets `TEST_RUSAGE`. Only `go/Makefile:131-135` and tests in `internal/ciparity` and `acs/cycle2563` name it (a search of `go/`, 2026-12-01). The Makefile hook reaches only the `make` targets. The rusage reader of `testrusage` is in `package main` (`go/cmd/testrusage/rusage_unix.go:10-24`), so no other package can import it.
*Implication:* no floor records its CPU today, and the reader code is not reusable.

**F9** Two probes on this host (Go `go1.27.2 darwin/arm64`, 2026-12-01):

- A test run through `go test -exec <scratch>/testrusage ./internal/lanetime/` stored no test cache entry on two runs. The go command printed "reading testlog: open …/testlog.txt: no such file or directory".
- `/usr/bin/time` gave 0.39 s of user CPU for an `awk` loop, and 0.38 s when the same loop ran as a reaped grandchild of `/bin/sh`.

*Implication:* the rusage of the `go test` process holds the CPU of its compile, link and test children. The `-exec` wrapper misses the compile and link, and it blocks the test cache that T3 needs.

**F10** Under `-count=1`, `GODEBUG=gocachetest=1` prints only "testcache: caching disabled for test argument: -test.count=1", with no package name (probe, 2026-12-01). `go help testflag` says: "The idiomatic way to disable test caching explicitly is to use -count=1."

The scan shadow decides that a package is cacheable from its tags, the hand list and a purity rule (`go/internal/phases/ship/scanshadow.go:220-225`). It adds each other package to one count, `uncacheable` (`scanshadow.go:185-187`), and it emits that count with no split and no signal code (`scanshadow.go:311-343`). For cycle 2702, the tally was 83 package results, 82 uncacheable and 1 recorded. In wave 194, the 33 `scanShadow.finish` lines hold 4,052 package results, and 3,961 of them are uncacheable.
*Implication:* the `GODEBUG` text of a floor carries no reason for each package today. The reason that the plan needs (research F3.2: 97.8% uncacheable) is the split of the shadow count.

**F11** The pool already stamps a `cause` on each idle signal (`go/internal/orchestrator/idle_cause.go:44-75`). `lanetime.IdleUse` sums free slot-hours by cause (`go/internal/lanetime/idle.go:11-25`), and PQ8 reads it (`go/internal/pipelinerates/idlecause.go:14-34`). In the window of wave 194, all 17 idle signals carry a cause: 14 `run_cap` and 3 `operator_stop`. `evolve wave latency` does not print the split (`go/cmd/evolve/cmd_wave_latency.go:142-173`).
*Implication:* the plan gap "no idle cause" is closed in code. T0 only puts the split in the wave report.

**F12** The host sampler writes one line at each tick to `.evolve/logs/host-pressure.ndjson` (`go/cmd/evolve/cmd_loop_hostpressure.go:66-70`, path at `:118-119`). Each line holds `ts`, `load1`, `cpus` and `load_per_core`. The tick is `sample_s`, 15 s by default (`go/internal/policy/fleet_adaptive.go:57`). `LOOP_ORCH_HOST_PRESSURE` is a different series: the sampler emits it only when the cap changes (`go/internal/orchestrator/host_pressure.go:16-21`; registry text "One event per change of the cap", `orchestrator.go:85`). On 2026-12-01 the sample file held 31,424 lines, and `.evolve/signals.ndjson` held 453 `LOOP_ORCH_HOST_PRESSURE` lines.

In the window of wave 194 (2026-11-28T15:07:31Z to 2026-11-29T22:18:13Z, 112,242 s), the file holds 7,472 samples, all with `cpus` 14. One gap between two samples is longer than 30 s: 192 s. Weighted by time, `load_per_core` has p50 1.616, p90 6.294 and a maximum of 15.356.

PQ5 gives the model minutes and the tokens per ship, with no split by CLI family (`go/internal/pipelinerates/cost.go:10-36`). Each line of `llm-calls.ndjson` holds `cli`, `tokens`, `usage_status` and `duration_ms`.
*Implication:* the load series is the sample file, not the change events, because the change events fall at the extremes of the load. The load series and the burn per family need a reader, not a new signal.

**F13** `HOST_VERIFY_LOCK_WAIT` is the precedent for a host measure. `verifylock.Observer` times the wait and emits `source`, `wait_ms` and `outcome` (`go/internal/verifylock/observer.go:21-39`). Its Kind is `loop.warning`, with the severity INFO, or WARN when the run goes on unserialized or is abandoned (F23). The code is defined in `signalcenter` (`go/internal/signalcenter/event.go:228`, `registry.go:62`). `lanetime` reads it from the run dir (`go/internal/lanetime/read.go:81-85`) and subtracts it in each phase (`phases.go:104-109`).
*Implication:* each new T0 measure can follow this path from the emitter to the report.

**F14** Two rules bind the reader. `lanetime` imports only the standard library (`go/internal/lanetime/importgraph_test.go:11-32`), so it keeps code names as strings (`check.go:13-15`). `Normalize` rewrites a code that a module other than its owner emits (`go/internal/signalcenter/normalize.go:63-67`).
*Implication:* each measure has one code that one module owns, and each emitter sets that module.

**F15** The floor starts `go test` from four helpers, not one:

| Helper | Step | Where the floor calls it |
|---|---|---|
| `runCoverPass` (`build_floor_reviewer.go:401-409`) | cover | `coverPlan.run` and `runSplitCoverPasses`, after `firstCoverPass` (`:329-350`) |
| `realGoUnitTest` (`phase_bindings_selfcheck.go:108-118`), as `buildSelfCheckRunner` (`:28`) | selfcheck | `build_floor_reviewer.go:148-149`, `cover_changed_floor.go:99-100`, `build_persona_budget_check.go:36`, `build_testaudit_check.go:70` |
| `realGoUnitTestTagged` (`phase_bindings_selfcheck.go:100-106`), as `buildSelfCheckTaggedRunner` (`:30`) | tagged | `build_floor_reviewer.go:181` |
| `runGoTestJSONArgs` (`go/internal/phases/ship/repocontract.go:247-274`) | pack | the floor through `RunRepoContractPack` (`:133-138`), and the ship scan through `goTestJSONFn` (`:194`, `:235`) |

Each floor check runs inside `BuildHandoffFloor.Failures` or `StaticFailures` (`go/internal/core/build_handoff_floor.go:40`, `:53`). `Failures` has three callers (`build_handoff_floor.go:73`, `builder_selfcheck.go:85`, `reviewer.go:74`). The ship phase puts its scan shadow in the context at `ship.go:175`.
*Implication:* a rusage on the cover pass alone misses the self-check, tagged and pack processes. One scope in the context at the floor entry reaches each helper.

**F16** Some steps leave a marker today, and some leave none. The counts are for wave 194 (run dirs and ledger, 2026-12-01):

| Step | Marker today | Wave 194 |
|---|---|---|
| A ship that passes | a `ship` span with the verdict PASS | 16 cycles |
| A green composed verify that carries | a `composition-verdict` ledger line with the method `identical-rebase` (`identity_carry_forward.go:54`) or `scoped-review` (`composition_carryforward.go:192`) | 13 lines, all `identical-rebase` |
| A red composed verify | `ORCHESTRATOR_COMPOSED_GATE_DECLINED` (`composition_carryforward.go:51-55`) | 4 signals |
| A cover pass of the floor | `HOST_VERIFY_LOCK_WAIT` with `source=build-floor`, from `firstCoverPass` (`build_floor_reviewer.go:332-333`) | 108 signals in 17 cycles: 96 `acquired`, 12 `unserialized` |
| A ship scan | a line with the origin `scanShadow.finish` (`scanshadow.go:336-342`) | 33 lines |

The sibling spec T2a adds a third method, `identical-tree`, at its enforce stage (T2a D10 and D11, `docs/architecture/throughput-t2a.md:241-242` in `dev/cl-10x-t2a-identical-rebase`). That line records a skip: no gate runs, and each gate has the value `scan`. So no `HOST_COMPOSED_VERIFY` can match it, and it is not a marker of a composed verify.

These steps leave no marker that belongs to the step alone:

- A broken tree fence writes only to stderr (`identity_carry_forward.go:41-44`).
- A green verify that a patch-id or writer failure declines leaves no ledger line (`identity_carry_forward.go:49-60`, `composition_carryforward.go:203-206`).
- `GATE_REPO_MAIN_RED_PARKED` has two callers, a composed red and a ship error (`composed_gate_attribution.go:54`, `ship_recovery.go:84`), with one origin (`main_red_park.go:69`).
- The self-check, tagged and pack processes of the floor emit nothing, and the floor recorder has no signal center (`scanshadow.go:74-76`).

*Implication:* coverage can count only the steps that leave a marker. A step with no marker needs a static guard and an emitter test.

**F17** The composed gate runner gives only two statuses, `pass` and `fail` (`go/cmd/evolve/cmd_composition_wiring.go:129`, `:146`, `:151`). It gives `fail` for each error of `cmd.Run` (`:144-151`). `MissingComposedGates` counts each status other than `pass` as red (`go/internal/ciparity/composedgates.go:7-15`). The attribution rerun on `main` runs inside `declineComposedGates`, before the decline signal (`composition_carryforward.go:41`, `composed_gate_attribution.go:59-80`).

The error of `cmd.Run` does not show a timeout:

- A `go test` timeout panics and exits with status 1, so `make` exits with an error too (F6).
- A cancel of the context sends SIGTERM to `make` (`go/internal/sysexec/command.go:13-14`). `Wait` then returns the exit error, not the context error (`os/exec/exec.go:945-959`, Go 1.27.2).
- `composedGatesTo` and its callers set no deadline (`cmd_composition_wiring.go:105-116`, `composition_carryforward.go:34-38`).

*Implication:* today a timeout counts as a red of the change. The cause must come from the context error and from the output stream of the gate. The verify time and the rerun time are two durations.

**F18** S3 changes protected surfaces. `go/internal/guards/integrity_surface.go` protects `build_floor_reviewer.go` (`:109`, with `coverTestArgs` and the wait at the verification lock), `build_handoff_floor.go` (`:200`), `phase_bindings_selfcheck.go` (`:204`), `phases/ship/ship.go` (`:174`) and `phases/ship/repocontract.go` (`:293`). Tests pin the argv of the floor today:

- `TestCoverTestArgs_*` (`base_red_floor_test.go:329`, `floor_tagged_budget_test.go:35`, `cover_changed_floor_test.go:68`);
- `TestUnitTestArgs_RunAChangedPackageUnderTheSharedBudget` (`floor_tagged_budget_test.go:23`);
- `TestRepoContractTestArgs_*` (`repocontract_addedtest_defects_test.go:160`, `:183`).

The lock wait of the floor has its own pins. Before the verify-lock FIFO change, one pin held the wait bound of `coverLockWait`. The FIFO change deleted `coverLockWait` and that pin, and added two FIFO pins (F23). S3 builds on the FIFO tree, so the FIFO pins apply to S3.
*Implication:* S3 is a console build of a protected surface. The argv pins and the FIFO pins must pass with no change.

**F19** The audit tier runs `go test` through `sysexec.Capture` (`go/internal/phases/audit/ciparitygate/command.go:21-36`). A `sysexec.RunFunc` returns only an exit code and an error (`go/internal/sysexec/sysexec.go:13-14`), so the caller never sees the process state. The CI-parity gates are a protected surface (`integrity_surface.go:137`).
*Implication:* a rusage of the audit tier needs a new runner on a protected surface. It is a different change from the floor helpers.

**F20** `regressiontia.PurePackages` leaves out each package whose analysis fails (`go/internal/regressiontia/regressiontia.go:141-155`, `:166-169`). The scan shadow stores the absent value as `false` (`scanshadow.go:266`). `cacheable` checks the tags first, then the hand list, then the purity (`scanshadow.go:220-225`).
*Implication:* today "impure" also counts a failed analysis. The split needs a fourth reason.

**F21** The ship phase takes the window only on its main path (`go/internal/phases/ship/native.go:279-280`). Three paths return before it: `verify-self-sha` (`:244`), `push-only` (`:247`) and the post-push resume (`:258-264`). The ship holder also skips the window for a dry run, for a class other than `cycle` and for a held lease (`shipwindow_lease.go:20`).
*Implication:* a ship that passes is a good marker for a grant, but not a perfect one.

**F22** Each line of a run dir carries the process id of its writer (`go/internal/lanetime/read.go:30`). `LOOP_ORCH_LANE_EXITED` carries no cycle (`.evolve/signals.ndjson`, the line of 2026-11-30T14:36:00Z). The registry text of `LOOP_LOST` says: "A reader makes this record, and no log holds it" (`go/internal/signalcenter/registry.go:58`).
*Implication:* the end of a holder process is visible in its own run dir, and not in a loop event.

**F23** The operator approved the verify-lock FIFO change on 2026-11-30 (open questions 7 and 11 of `docs/plans/wave-stall-detection-and-verification-capacity-2026-11.md`, lines 405 and 409, in `dev/cl-verifylock-fifo-rb1`). On 2026-12-01 the change was staged in that worktree. It reached the local integration main later, in `90096e3a47`. In that tree:

- `coverLockWait` is deleted. `firstCoverPass` waits in a first-come first-served queue with no bound of its own (`build_floor_reviewer.go:328-353` of that tree).
- When the context ends in the queue, the acquire returns `verifylock.ErrAbandoned` (`verifylock.go:28`). The floor then returns `coverStatusPlumbingError` and starts no `go test` (`build_floor_reviewer.go:337-338`).
- `HOST_VERIFY_LOCK_WAIT` gets a third outcome, `abandoned`, with the severity WARN (`verifylock/observer.go:65-79`).
- Two pins replace the pin of `coverLockWait`. `TestScopedCoverProfile_BehindAHeldLockWaitsInTheQueueStartsNoGoTestAndRecordsNoAbnormalEvent` holds that a floor behind a held lock waits in the queue. It starts no `go test` and records no abnormal event (`floor_cover_lock_wait_test.go:41` of that tree). `TestScopedCoverProfile_AContextThatEndsInTheQueueIsAPlumbingErrorStartsNoGoTestAndLeavesNoTicket` holds that a context that ends in the queue is a plumbing error. It starts no `go test` and leaves no ticket (`:78`).
- The rationale of `integrity_surface.go:109` names "a first-come first-served queue with no bound of its own, never an unserialized run" in place of `coverLockWait`.
- The change also edits `shipwindow.go` (`NextTicketName`, which `Acquire` calls at `:124`), `signalcenter/event.go` and `signalcenter/registry.go`. S1 changes the same three files.

*Implication:* after the FIFO change, a floor that an operator stop cancels in the queue leaves a lock-wait marker with no cover line. Wave 194 had 3 `operator_stop` idle signals (F11). If the floor marker counts `abandoned`, one such stop makes `base.floor` not citable. S1 and S3 must start from a main that holds the FIFO change.

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. Signals at the source, one leaf reader | Each measure is a signal in the run dir of its cycle. `lanetime` reads the signals, and `evolve wave latency` prints a `base` object. |
| B. A record at the end of a wave | A writer adds the measures to the wave record when the wave stops, as the inbox item text says ("in the wave record"). |
| C. A rebuild from logs and the ledger | A parser reads `loop.log`, the run dirs and the ledger after the wave, as the research did. No emitter changes. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment. The reason of each score is below the table.

| Criterion | A | B | C |
|---|---|---|---|
| Precision at the source | 5 | 4 | 1 |
| A crash in the wave keeps the data | 4 | 2 | 5 |
| One source for each number | 5 | 2 | 4 |
| Citable with `n` and coverage | 5 | 4 | 2 |
| Reuse of the readers that exist | 5 | 2 | 2 |
| No effect on any decision | 5 | 5 | 5 |
| Size of the first slice | 4 | 3 | 4 |
| **Total** | **33** | **22** | **23** |

**Why each score.**

- **Precision.** A stamps each event with its own clock. B needs the same events to aggregate, so it adds a step. C reads lines without a timestamp, with an error of up to 17 minutes (F1). C has no data for T or CPU at all (F4, F8).
- **Crash.** A writes each event when it happens, and the report shows an open hold. B loses a wave that stops before its end step. C reads what the logs kept.
- **One source.** A derives each number and stores no copy. B stores a second copy of each number beside the signals that it reads.
- **Reuse.** A extends the path of F13: `lanetime`, `wave latency` and PQ8. B and C add a new reader.

**Why A wins.** A is the only design that gives a timestamped number with `n` and coverage, from one source. It reuses the path of `HOST_VERIFY_LOCK_WAIT`, which already serves the lock-wait column of `wave latency`.

**What changes our mind.** If coverage stays below the bar in a full wave for a structural reason, we revisit B for that measure. An example is a holder that cannot reach a signal center. If the fields of one signal pass `signalcenter.MaxLineBytes`, we revisit the field set.

## 5. The design

The flow of each measure:

```mermaid
flowchart LR
  SW["shipwindow.Acquire / Release"] -->|OnAcquired, OnReleased| H1["ship holder"]
  SW -->|OnAcquired, OnReleased| H2["recovery holder"]
  H1 --> RD[("runs/cycle-N/signals.ndjson")]
  H2 --> RD
  CV["core: identityCarryForward, scopedMergeCarryForward"] -->|HOST_COMPOSED_VERIFY| RD
  FL["floor and ship scan: four go test helpers"] -->|HOST_TEST_RUSAGE| RD
  SS["scanShadow finish / floor recorder"] -->|SHIP_SCAN_SHADOW_TALLY| RD
  RD --> LT["lanetime.BaseOf"]
  ST[(".evolve/signals.ndjson")] --> LT
  HP[(".evolve/logs/host-pressure.ndjson")] --> LT
  LC[("runs/cycle-N/llm-calls.ndjson")] --> LT
  LG[(".evolve/ledger.jsonl")] --> LT
  LT --> WL["evolve wave latency --json: base"]
```

### 5.1 The signals

| Code | Module | Kind | Severity | Emitter | Fields | When |
|---|---|---|---|---|---|---|
| `SHIP_WINDOW_ACQUIRED` | `ship` | `ship.warning` | INFO; WARN for `cancelled` and `error` | `phases/ship/shipwindow_lease.go`, `core/shipwindow_hold.go` | `holder`, `wait_ms`, `outcome` | Each return of `shipwindow.Acquire` |
| `SHIP_WINDOW_RELEASED` | `ship` | `ship.warning` | INFO; WARN for `lost` | the same two holders | `holder`, `hold_ms`, `outcome` | Each `Lease.Release` |
| `HOST_COMPOSED_VERIFY` | `host` | `loop.warning` | INFO | `core/identity_carry_forward.go`, `core/composition_carryforward.go` | `site`, `ms`, `outcome`, `carried`, `gates`, `causes`, `attribution_ms` | Each composed verify |
| `HOST_TEST_RUSAGE` | `host` | `loop.warning` | INFO; WARN for `usage=unavailable` | `internal/rusage`, called by the four helpers of F15 | `source`, `step`, `wall_ms`, `user_s`, `sys_s`, `peak_rss_mb`, `exit`, `usage` | Each `go test` process of the floor and of the scan |
| `SHIP_SCAN_SHADOW_TALLY` | `ship` | `ship.warning` | INFO | `phases/ship/scanshadow.go`, `scanshadow_enforce.go` | the fields of today, plus `gate`, `uncacheable_tags`, `uncacheable_hand_listed`, `uncacheable_impure`, `uncacheable_unknown` | Each ship scan and each floor pack |

The Kind and the severity follow the precedents: the break codes and `scanShadow.finish` for the `ship` codes, and `HOST_VERIFY_LOCK_WAIT` for the `host` codes (F13).

The values of the fields:

- `holder` is `ship` or `recovery`. `site` is `identity` or `scoped`.
- The `outcome` of a grant is `acquired`, `cancelled` or `error`. The `outcome` of a release is `released` or `lost`.
- The `outcome` of a composed verify is one of five classes, in this order of precedence:
  1. `fence_broken`: the gate set did not leave the tree as it found it.
  2. `green`: each composed gate passed.
  3. `main_red`: `parkComposedRed` parked the lane.
  4. `infra`: each red gate has the cause `timeout`, `cancelled` or `start` (D20).
  5. `red`: each other result.
- `carried` is `true` when the green wrote its ledger line, and `false` for each other result.
- `gates` lists the red gates. `causes` lists `gate:cause` for each red gate, with the cause `exit`, `timeout`, `cancelled` or `start`.
- `ms` is the time of the gate set only. `attribution_ms` is the time of the rerun on `main`, and 0 when no rerun ran (D23).
- `source` is `build-floor` or `ship-scan` in T0. The list is open: T3b adds `audit-tier` (T0-Q6), the local-first plan adds `local-floor` (T0-Q9), and the registry text of the code lists each value. `step` is `cover`, `selfcheck`, `tagged` or `pack` (F15). `usage` is `measured` or `unavailable`.
- `gate` is `ship` or `build-floor`. The four reason counts follow D11.
- Each duration is an integer count of milliseconds. Each CPU value is a decimal count of seconds. `peak_rss_mb` is a decimal count of MiB.

### 5.2 Decisions: data and signals

| Id | Decision | Because (findings) | Rejected options and why |
|---|---|---|---|
| D1 | Each measure is a signal in the run dir of its cycle. The report derives each number and stores no copy. | F13, design A | A field in the wave record (design B): a wave that stops early writes nothing, and the record is a second copy. |
| D2 | `shipwindow.Options` gets two callbacks, `OnAcquired` and `OnReleased`. They carry the wait and the hold from the clock of the package. | F2, F3 | A timer in each holder: two copies of the clock logic, and a holder does not see the queue time of the ticket. |
| D3 | Both holders emit `SHIP_WINDOW_ACQUIRED` and `SHIP_WINDOW_RELEASED` with the module `ship` and the field `holder`. | F2, F14 | One code for each module, as the break codes do: the reader then joins two codes for one measure. |
| D4 | `Acquire` calls `OnAcquired` on each return: a grant, a cancel of the context or an error. `Release` calls `OnReleased` with `lost` when `Lease.Err` is set. | F1, F3 | A signal only on a grant: a lane that gives up after a long wait leaves no record. |
| D5 | `signalcenter` defines and registers `SHIP_WINDOW_ACQUIRED`, `SHIP_WINDOW_RELEASED`, `HOST_COMPOSED_VERIFY` and `HOST_TEST_RUSAGE`. `phases/ship` defines and registers `SHIP_SCAN_SHADOW_TALLY`, beside the scan codes (`scanshadow.go:24-35`). | F13, F2, F15 | All codes in `phases/ship`: `core` cannot import `phases/ship`, so the recovery holder and the floor cannot name them. |
| D6 | `identityCarryForward` and `scopedMergeCarryForward` each emit one `HOST_COMPOSED_VERIFY` through one deferred emit, after the gate set runs. `declineComposedGates` returns `main_red` when `parkComposedRed` parks the lane, and `red` otherwise. The emitter then marks a `red` as `infra` from the causes of D20. | F4, F5, F16 | An emit in `gatesOnIntactTree` or `runComposedGates`: neither sees the park or the ledger write (`identity_carry_forward.go:95-107`, `composition_carryforward.go:76-84`, `:203-206`). |
| D7 | The T2b rule reads `p_int_cycles`: the cycles with a `red` over the cycles with a `green` or a `red`. `p_int` for each verify is `red / (green + red)`. `main_red`, `infra` and `fence_broken` stay out of both. | F5, F6, F17 | `p_int` for each verify as the rule input: a change that is verified again counts more than once (cycle 2707 had 4 verifies, F6). |
| D8 | T0 adds no field to the integration stage. At `local` (ADR-0177), the verdict record of the local floor holds the time and the outcome of each landing verify. T2b reads it for the `integration` site. | F7, ADR-0177 | A `HOST_COMPOSED_VERIFY` from the landing: a second copy of the verdict record. Data from GitHub CI: ADR-0177 rules it out as everyday evidence. |
| D9 | Each helper of F15 records the rusage of its process from `cmd.ProcessState` and emits one `HOST_TEST_RUSAGE` with its `step`. `BuildHandoffFloor.Failures` and `StaticFailures` put a `rusage.Scope` with `source=build-floor` in the context. The ship phase puts one with `source=ship-scan` beside its scan shadow (`ship.go:175`). | F8, F9, F15 | `coverPlan` only: it misses three of four helpers (F15). `go test -exec testrusage`: it misses compile and link, and blocks the test cache (F9). A new parameter on `RepoContractPackFn`: three callers change (`cmd_cycle_config.go:67`, `guardcmd/commitgate.go:17`, `seed_floors.go:23`). |
| D10 | A new package, `go/internal/rusage`, holds the reader `Of`, moved from `cmd/testrusage`, and the context `Scope`. `Scope` has the fields of `verifylock.Observer`: `Signals`, `Cycle`, `RunID` and `Source` (`observer.go:14-19`). | F8, F13 | A second copy of the reader in `core`: two copies of one rule. |
| D11 | The scan shadow splits `uncacheable` into four reason counts, in the order of `cacheable`: `tags`, then `hand_listed`, then `impure`, then `unknown`. A package with tags and a hand-list entry counts under `tags`. `unknown` counts a package that the purity analysis left out (F20). | F10, F20 | Three reasons: a failed analysis then counts as impure, and T3a reads a wrong share. |
| D12 | Idle, load and burn add no signal. The report reads `IdleUse` and `SlotUse`, the sample file of F12, and `llm-calls.ndjson`. Burn sums tokens with the rule of `cyclespend.Sum` (`go/internal/cyclespend/spend.go:30-43`). The sample file follows the log path of the loop. So `wave latency` resolves the path with `hostSamplesFilePath` (`cmd_loop_hostpressure.go:118-127`) and gives it to `lanetime`. | F11, F12 | The `LOOP_ORCH_HOST_PRESSURE` series for load: it has a point only at each change of the cap (F12). A new idle signal: the cause is already on each idle signal. |
| D20 | `ciparity.GateOutcome` gets a field `Cause`. The composed gate runner sets it by the cause rules below this table. `Status` stays `fail`, so `MissingComposedGates` gives the same result. | F6, F17 | Two new `Status` values: each reader of `Status` changes. The exit status alone: a `go test` timeout and a cancel both exit, so the cause is always `exit` (F17). A search of the 20-line tail: the tail of cycle 2707 holds the goroutine dump, not the panic line (F6). |
| D23 | `ms` is the time of the gate set. The attribution rerun on `main` goes to `attribution_ms`. | F17 | One duration: a red that `main` owns then gives a larger T, and T2a and T2b read the time of a rerun as verify time. |
| D25 | The ship scan sets `SHIP_SCAN_SHADOW_TALLY` on its `finish` line. The floor recorder reads the scope in `begin` and emits the same tally from `note`, with `gate=build-floor`. `repocontract.go` does not change for S4. | F10, F15, F16 | Pass the signal center through `RunRepoContractPack`: it changes a protected function and its three callers (D9). |

**The cause rules of D20.** The runner checks these rules in order, and the first match sets `Cause`:

1. `ctx.Err()` is `context.DeadlineExceeded`: `timeout`.
2. `ctx.Err()` is `context.Canceled`: `cancelled`.
3. A line of the gate output starts with `panic: test timed out after`, the text of a `go test` timeout: `timeout`.
4. `cmd.Run` returns an exit status: `exit`.
5. `cmd.Run` returns another error: `start`.

A line matcher beside the tail writer reads each line of the output stream as it comes. So a long goroutine dump cannot push the panic line out of the tail buffer. The prefix has one home: an exported constant of `ciparity`, beside `GateOutcome`. The runner and `ciwatch` import `ciparity` today, so `ciwatch` reads the constant there in place of its own copy (`ciwatch/classify_source.go:349`). `baseattr` also parses `go test` output, but it is a protected surface (`integrity_surface.go:283`), and `ciparity` is not.

### 5.3 Decisions: the reader and the verb

| Id | Decision | Because (findings) | Rejected options and why |
|---|---|---|---|
| D13 | `lanetime` reads each new code from the run dir, as it reads `HOST_VERIFY_LOCK_WAIT`. It keeps each code as a string constant. | F13, F14 | An import of `signalcenter` into `lanetime`: it breaks the leaf rule of `importgraph_test.go`. |
| D14 | A test in `cmd/evolve` checks that each string of `lanetime` equals a registered code of `signalcenter` (AT14). | F14 | No check: a rename of a code silently gives `n = 0`. |
| D15 | `evolve wave latency` gains a `base` object in `--json` and a `base` block in its text. `--cycles A-B` gives the same object. | F11, G7 | A new verb: `wave latency` already holds the scope, the samples and the lock-wait column. |
| D16 | Each measure has `n`, `markers`, `coverage`, `first_cycle`, `checks` and `citable`. `markers` is the denominator of coverage (section 6.1). A value with `n = 0` is `null`, never 0, and `checks` is then empty. A token value with no measured call is `null`. `composed_verify` has two counts in place of `n`: `n_t` counts each verify, and `n_pint` counts `green` plus `red`. `burn` has no top-level `coverage` or `citable`: each family has its own, because a shadow cites one family. | G7 | A zero for no data: a p_int of 0 from no verifies passes the rule of the plan by mistake. |
| D17 | Coverage of each measure follows the table of section 6.1. A measure is citable when its coverage meets its bar and each check of section 6.2 passes. The bar is 1.0, except for load (D21). | F16, G7 | Citable on any data: a wave half built with T0 gives a biased sample. |
| D21 | The load measure is citable at a coverage of 0.99 or more. | F12 | A bar of 1.0: wave 194 gives 0.9986, so the load of a normal wave is never citable. |
| D22 | A grant with no release is `open` when its process later wrote the end of the scope of its holder. For `ship`, the end is a `phase.outcome` or `phase.aborted` of the phase `ship`. For `recovery`, the end is the same line, or a `phase.dispatched` of another phase. Each other grant with no release is `abandoned`. Only an `open` hold fails the check. A holder writes other lines while it holds the window, so a later line of any kind is no proof. | F22 | `open_holds = 0` for each hold: one process stop during a hold makes the wave not citable. A loop end event: it carries no cycle, or no log holds it (F22). |
| D24 | The floor time of a cycle is the sum of `wall_ms` of its `build-floor` rusage lines, plus its `build-floor` lock waits. T1 reads the p90 of this time over the cycles of the wave. | F15, F13 | One floor span signal: the floor runs from three callers (F15). The gate time of the build phase in `lanetime`: it holds host work that is not a test, and the gaps between model calls. |
| D26 | `markers` of 0 gives `coverage` `null` and `citable` false. `first_cycle` is the first cycle of the range that has a T0 line of the measure. | D16 | A coverage of 0 for no marker: a division by zero reaches the JSON. |
| D27 | `BaseOf` reads the run dirs in its own pass. `ReadCycles` and `Cycle` stay unchanged, so only the two callers of AT13 can read a T0 line. | F14, AT13 | A new field of `Cycle`: each caller of `ReadCycles`, such as routing, then sees a T0 line. |

### 5.4 Decisions: policy and failure modes

| Id | Decision | Because (findings) | Rejected options and why |
|---|---|---|---|
| D18 | T0 adds no policy key and no ADR. It selects no behavior, so it has no mode (plan D12). | Plan D12 | A mode key for T0: a key that selects nothing is a feature flag. |
| D19 | An emitter never changes the result of its step. Each failure mode below keeps the step result of today. | Inbox acceptance 5 | A floor that fails when its rusage is unavailable: a measure then changes a verdict. |

| Failure | Behavior | Evidence that the reader shows |
|---|---|---|
| The signal center is nil | `Emit` returns at once (`go/internal/signalcenter/center.go:107-110`). The step goes on. | Coverage falls below the bar, so the measure is not citable. |
| The context holds no `rusage.Scope` | The helper runs its process and emits nothing, as today. An example is the commit gate, which has no cycle. | No line. The floor of a cycle always has a scope (D9). |
| `Acquire` is cancelled or fails | `OnAcquired` reports `cancelled` or `error` with the wait. The holder logs and goes on unleased, as today. | `unleased` counts in `base.ship_window`. |
| The process stops during a hold | No `SHIP_WINDOW_RELEASED` line. | `abandoned_holds` counts it (D22). The reader does not invent a hold time. |
| The rusage is unavailable | `usage=unavailable`, with no CPU fields. The floor verdict does not change. | `unavailable` counts in `base.floor` or `base.scan`. |
| The gate tree changes under the verify | `outcome=fence_broken`, as `gatesOnIntactTree` declines today (`identity_carry_forward.go:95-107`). | `fence_broken` counts, outside p_int. |
| A composed gate times out, is cancelled or does not start | `outcome=infra` when each red gate has one of these causes (D20). | `infra` counts, outside p_int. |
| The context of a floor ends in the queue of the verification lock (F23) | `outcome=abandoned` on the lock wait, and no `go test` starts. | `abandoned` counts in `base.floor`, outside the markers (section 6.1). |
| The floor stops on another plumbing error after the lock and before its first cover pass | A lock-wait marker with no cover line. An example is an error of `coversplit.Load`. | Coverage of `base.floor` falls below 1.0, so the floor measure of that wave is not citable. |
| A list field is long | `gates` and `causes` hold at most the composed gate set of four gates (`composedgates.go:5`). | None needed. |

Both clocks of a hold or a wait are read in one process. A difference of two `time.Now()` values uses the monotonic clock ([Go `time` package](https://pkg.go.dev/time#hdr-Monotonic_Clocks)), so no duration is negative. The first draft had a `clock_skew` field for this case, and this revision removes it.

### 5.5 A worked example: wave 194 in the shape of the report

Wave 194 ran before T0. So the reader gives coverage 0 for each measure that needs a new signal, and real values for idle, load and burn. The block below is the `base` object that the reader gives for wave 194 after S1 to S5 land. Each value comes from the sources of F6, F11, F12 and F16, and from these commands of 2026-12-01: `evolve wave latency --wave 194 --json` and `evolve quality show --scope wave --json`.

```json
{
  "wave": 194, "first_cycle": 2687, "last_cycle": 2721,
  "base": {
    "ship_window": {"n": 0, "coverage": 0, "markers": 16, "first_cycle": null, "checks": [], "citable": false,
                    "wait_total_s": null, "wait_p50_s": null, "wait_p90_s": null, "hold_total_s": null, "hold_p90_s": null,
                    "unleased": 0, "open_holds": 0, "abandoned_holds": 0, "by_holder": {}},
    "composed_verify": {"n_t": 0, "n_pint": 0, "coverage": 0, "markers": 17, "first_cycle": null, "checks": [], "citable": false,
                        "green": 0, "carried": 0, "red": 0, "infra": 0, "main_red": 0, "fence_broken": 0, "skipped": 0,
                        "p_int": null, "p_int_cycles": null, "t_p50_s": null, "t_p90_s": null,
                        "t_by_site": {}, "attribution_total_s": null},
    "floor": {"n": 0, "coverage": 0, "markers": 108, "first_cycle": null, "checks": [], "citable": false,
              "cpu_total_s": null, "peak_rss_max_mb": null, "by_step": {},
              "cycle_floor_p50_s": null, "cycle_floor_p90_s": null, "unavailable": 0, "abandoned": 0},
    "scan": {"n": 0, "coverage": 0, "markers": 33, "first_cycle": null, "checks": [], "citable": false,
             "cpu_total_s": null, "peak_rss_max_mb": null, "wall_total_s": null, "unavailable": 0},
    "cache": {"n": 0, "coverage": 0, "markers": 33, "first_cycle": null, "checks": [], "citable": false, "by_gate": {}},
    "idle": {"n": 17, "markers": 17, "coverage": 1.0, "first_cycle": 2687, "citable": true,
             "checks": [{"name": "unattributed_not_negative", "pass": true}],
             "slot_hours_by_cause": {"operator_stop": 16.94, "run_cap": 13.74},
             "capacity_slot_hours": 155.97, "used_slot_hours": 125.29, "unattributed_slot_hours": 0.00},
    "load": {"n": 7472, "markers": 112242, "coverage": 0.9986, "first_cycle": 2687, "checks": [], "citable": true,
             "max_gap_s": 192, "load_per_core_p50": 1.616, "load_per_core_p90": 6.294, "load_per_core_max": 15.356},
    "burn": {"n": 447, "markers": 447, "ships": 16, "first_cycle": 2687, "checks": [], "by_family": {
      "claude": {"calls": 414, "measured_calls": 414, "coverage": 1.0, "citable": true,
                 "fresh_tokens": 21977530, "cache_read_tokens": 330191746, "model_minutes": 1748.81,
                 "tokens_per_ship": 1373595.6, "model_minutes_per_ship": 109.30},
      "agy": {"calls": 30, "measured_calls": 25, "coverage": 0.833, "citable": false,
              "fresh_tokens": 6748475, "cache_read_tokens": 132338030, "model_minutes": 399.73,
              "tokens_per_ship": 421779.7, "model_minutes_per_ship": 24.98},
      "agy-claude": {"calls": 3, "measured_calls": 0, "coverage": 0, "citable": false,
                     "fresh_tokens": null, "cache_read_tokens": null, "model_minutes": 1.10,
                     "tokens_per_ship": null, "model_minutes_per_ship": 0.07}}}
  }
}
```

How to read the block:

- `markers` is the denominator of coverage (section 6.1). Each new measure has markers and no T0 line, so its coverage is 0 and its values are `null`.
- `unattributed_slot_hours` is 155.97 − 125.29 − 16.94 − 13.74, which is 0.00 to two decimals. The PQ8 values are rounded to two decimals.
- `load` covers 112,080 s of 112,242 s: the gap of 192 s covers only 30 s, which is 2 × `sample_s` (D21).
- `burn` follows D12 and D16. Each family has its own coverage and `citable`, and `calls` is the denominator. `fresh_tokens` of `agy` comes from 25 measured calls of 30, so the family is not citable.

When each marker has its T0 line, the composed verify of wave 194 gives `green` 13, `carried` 13 and `red` 4. The decline of cycle 2707 at 11:59:44Z gives the `causes` `test:exit` and `apicover:timeout` (F6). Its `test` gate exited, so its class is `red`, not `infra` (D20). The other three reds have only the cause `exit`, so `infra` is 0.

`p_int_cycles` is 3 / 13 = 0.231: 13 cycles had a composed verify, and 3 of them (2688, 2707 and 2710) had a red. `p_int` is 4 / (13 + 4) = 0.235. Synthesis.

### 5.6 The fields of each measure

Each measure also has the common fields of D16. Each p50 and p90 is a nearest-rank percentile. For load, each sample has the weight of the time that it covers (section 6.1).

| Measure | `n` counts | Other fields |
|---|---|---|
| `ship_window` | grants | `wait_total_s`, `wait_p50_s`, `wait_p90_s` over the grants; `hold_total_s`, `hold_p90_s` over the releases; `unleased` (grants with `cancelled` or `error`); `open_holds` and `abandoned_holds` (D22). `by_holder` gives `n` and these wait and hold fields for each holder, because the two holders hold different spans (F2). |
| `composed_verify` | `n_t` and `n_pint` (D16) | the class counts of section 5.1, `carried` and `skipped` (F16); `p_int` and `p_int_cycles` (D7); `t_p50_s` and `t_p90_s` over each verify. `t_by_site` gives `n`, `t_p50_s` and `t_p90_s` for each site. `attribution_total_s` sums `attribution_ms`. |
| `floor` | `build-floor` rusage lines | `cpu_total_s` (user plus sys); `peak_rss_max_mb`; `by_step` with `n`, `cpu_s` and `wall_s` for each step; `cycle_floor_p50_s` and `cycle_floor_p90_s` (D24); `unavailable`; `abandoned` (F23) |
| `scan` | `ship-scan` rusage lines | `cpu_total_s`, `peak_rss_max_mb`, `wall_total_s` and `unavailable` |
| `cache` | tallies | `by_gate`: for `ship` and `build-floor`, `packages`, `uncacheable`, `tags`, `hand_listed`, `impure` and `unknown` |
| `idle` | idle signals | `slot_hours_by_cause` from `IdleUse`; `capacity_slot_hours` and `used_slot_hours` from `SlotUse`; `unattributed_slot_hours`, which is capacity minus used minus the sum by cause |
| `load` | samples | `max_gap_s`, `load_per_core_p50`, `load_per_core_p90` and `load_per_core_max` |
| `burn` | model calls | `ships` (the cycles with a ship PASS); `by_family`, with the family of `baseFamily` (`go/internal/lanetime/cycle.go:74-83`) as the key. Each family has `calls`, `measured_calls`, `coverage`, `citable`, `fresh_tokens`, `cache_read_tokens`, `model_minutes`, `tokens_per_ship` and `model_minutes_per_ship`. |

## 6. Shadow, citation and the enforce bar

T0 is shadow by nature. No gate, admission or ship decision reads its signals, and a static guard proves it (AT13). So T0 has no enforce step: each signal is on from the landing of its slice. This is the case that the plan names for T0: "Measurement before enforce: none. T0 is shadow by nature. It runs for at least two waves" (plan, section 6.2).

The bar applies to citation, not to enforce. A later component cites a T0 measure only from a wave where `citable` is true for that measure. A T0 measure is verified green when two consecutive waves report it citable. A wave with a cycle that ran before the slice has a marker with no T0 line, so its coverage is below 1.0. So the bar needs no version marker in the cycles.

Each T0 number comes from the local run dirs, `.evolve/ledger.jsonl` and `.evolve/logs/`. No T0 measure, check or acceptance test reads a GitHub CI run (ADR-0177). The acceptance tests run on the local floor and in the commit gate.

### 6.1 Coverage

Coverage is the number of markers that a T0 line matches, over the number of markers. Each row below gives the unit, the denominator and the rule that matches a T0 line. The last column gives the denominator of wave 194 (F16).

| Measure | Unit | Denominator: the markers | A marker counts in the numerator when | Wave 194 |
|---|---|---|---|---|
| `ship_window` | cycle | the cycles with a `ship` span that has the verdict PASS | the run dir of the cycle has at least one `SHIP_WINDOW_ACQUIRED` | 16 |
| `composed_verify` | verify | each `composition-verdict` ledger line of a cycle of the wave other than an `identical-tree` line, and each `ORCHESTRATOR_COMPOSED_GATE_DECLINED` | the same cycle has a `HOST_COMPOSED_VERIFY` of the matched class: `green` with `carried=true` for a ledger line, and `red` or `infra` for a decline | 17 |
| `floor` | cover pass | each `HOST_VERIFY_LOCK_WAIT` with `source=build-floor` and the outcome `acquired` or `unserialized` | a `HOST_TEST_RUSAGE` with `source=build-floor` and `step=cover` follows it, before the next marker of the cycle | 108 |
| `scan` | ship scan | each `scanShadow.finish` line with `packages` above 0 | a `HOST_TEST_RUSAGE` with `source=ship-scan` and `step=pack` comes after the previous `finish` line of the cycle and before this one | 33 |
| `cache` | tally | each `scanShadow.finish` line | the line carries the code `SHIP_SCAN_SHADOW_TALLY` and the four reason counts | 33 |
| `idle` | idle signal | each `LOOP_ORCH_POOL_IDLE` and `LOOP_ORCH_POOL_UNDERFILLED` in the window (`idle.go:9`) | its `cause` is not empty and not `unknown` | 17 |
| `load` | second | the seconds of the wave window, from the first span start to the last span end | a sample covers the time to the next sample, at most 2 × `sample_s` | 112,242 |
| `burn` | model call | each line of `llm-calls.ndjson` of the family | its `usage_status` is `measured` (`spend.go:38`) | 447: 414 `claude`, 30 `agy`, 3 `agy-claude` |

In a cycle with more than one marker of a class, the reader pairs the markers and the T0 lines in time order. Each T0 line matches one marker only.

Two kinds of record stay outside the denominator, and each has its own count:

- An `identical-tree` ledger line (T2a D10) counts in `composed_verify.skipped`. No gate ran, so no T0 line can match it (F16). A ledger line of a method that T0 does not name is a marker, so a new method lowers coverage and does not hide. Today the markers are the `identical-rebase` and `scoped-review` lines.
- A `build-floor` lock wait with the outcome `abandoned` counts in `floor.abandoned`. No `go test` started, so no T0 line can match it (F23). The current tree has no such outcome, so the rule holds before and after the FIFO change.

Some steps have no marker of their own (F16): `main_red`, `fence_broken`, a green with `carried=false`, and the `selfcheck`, `tagged` and `pack` processes of the floor. Coverage cannot see them. Two guards cover them instead. AT8 proves that each outcome path emits, and AT20 proves that each `sysexec.Command` of `go test` in the floor goes through a measured helper. The rerun of the reds on `main` is outside AT20 (section 11). A mutation probe removes each emit, and the test must turn red.

### 6.2 Checks

The checks of each measure run in the reader, as code. Each check compares a T0 count with a source that T0 does not write.

| Measure | Check | Independent source |
|---|---|---|
| `ship_window` | `open_holds` is 0. An `abandoned` hold passes (D22). | The process ids of the run dir (F22) |
| `ship_window` | Each release has an earlier grant of the same process. | The run dir |
| `composed_verify` | The greens with `carried=true` equal the `composition-verdict` lines of the cycles of the wave, other than the `identical-tree` lines. | `.evolve/ledger.jsonl`, which the ledger writer owns (F4) |
| `cache` | For each tally, the four reason counts add up to `uncacheable`. | The `uncacheable` count of today |
| `idle` | `unattributed_slot_hours` is −0.01 or more. | `SlotUse` (`slots.go:30-47`) |

The first draft also checked that the `red` count equals the decline signals. That check was circular, because the decline and the red come from one path. The decline is now a marker of coverage (section 6.1), and the red class needs it.

### 6.3 Citation

Each later shadow cites a field path and the wave, for example `evolve wave latency --wave 197 --json` at `.base.composed_verify.p_int_cycles`. The citation carries `n`, because a p_int from 3 verifies and a p_int from 30 differ in weight.

The consumers wait on these measures:

| Consumer | Measure | Decision rule of the plan |
|---|---|---|
| T1 | `floor.cpu_*`, `floor.peak_rss_max_mb`, `floor.cycle_floor_p90_s` (D24), `scan.*`, `load` | Tokens equal cores minus agent headroom. Enforce when the p90 floor time does not rise in shadow. |
| T2a | `composed_verify.t_*` for `site=identity`, `ship_window` | The re-check time that a byte-identical rebase saves |
| T2b | `composed_verify.p_int_cycles`, `composed_verify.t_*`, `ship_window` | p_int ≤ 0.1: batch-and-promote; 0.1 to 0.3: batch with BatchStop; ≥ 0.35: a prefix for each lane |
| T3a, T3b | `cache` | The share of each reason of a miss |
| T5a | `idle` | Idle slot-hours by cause |
| plan Q2 | `burn` | The quota burn per ship of each CLI family |

`p_int_cycles` is an upper bound of p_int. A flaky test that fails on the composed tree counts as a red of the change, because no flake tolerance exists yet (T0-Q7).

## 7. Rollback

Revert the landing unit of the slice. A revert commit lands through the landing path in force: the local landing at `local` (ADR-0177, decisions 4 and 7). Nothing goes to GitHub before an official release (ADR-0177, decision 2).

No policy key changes, and no state migrates. Old run dirs keep the new lines, and a reader without the slice skips an unknown code. If only an emitter is reverted, the reader reports `n = 0` and `null`, and the measure is not citable. No behavior depends on a T0 signal (D19, AT13), so a revert changes no verdict. A revert of S3 is a change to a protected surface, so it goes through the same console build as S3.

## 8. Red-first acceptance tests

Each test fails on the current tree (commit `8c239d5e60`), for the reason in the last column. The builder writes it first. A static guard is green on a clean tree by design, so its red-first proof is a probe: a seeded violation must turn it red.

| Id | Behavior | Home | Red today because |
|---|---|---|---|
| AT1 | A fake clock moves 90 s while a peer holds the window. `Acquire` then calls `OnAcquired` with a wait of 90 s and `acquired`. | `go/internal/shipwindow/` | `Options` has no `OnAcquired`. |
| AT2 | The context is cancelled after 30 s in the queue. `OnAcquired` gets 30 s and `cancelled`, and `Acquire` returns the context error as today. | `go/internal/shipwindow/` | The same. |
| AT3 | A lease that passed its hard cap is released. `OnReleased` gets the hold from the grant and `lost`. | `go/internal/shipwindow/` | `Options` has no `OnReleased`. |
| AT4 | The ship holder emits `SHIP_WINDOW_ACQUIRED` and `SHIP_WINDOW_RELEASED` with `holder=ship`, the times of the fake clock, and the Kind and severity of section 5.1. | `go/internal/phases/ship/` | The codes are not registered. |
| AT5 | The recovery holder emits the same two codes with `holder=recovery`. | `go/internal/core/` | The same. |
| AT6 | A run dir with two grants and one release gives the total wait and one hold. A grant with no release and a later end of the scope of its holder, by the same process, gives `open_holds` = 1 (D22). A grant with no release, and only other later lines of its process, gives `abandoned_holds` = 1 and `open_holds` = 0. A grant and a release of each holder give one entry for `ship` and one for `recovery` in `by_holder`. | `go/internal/lanetime/` | `lanetime` reads no window code. |
| AT7 | `wave latency --json` on a fixture gives `.base.ship_window`. Two cycles with a ship PASS, and a grant in only one, give coverage 0.5 and `citable` false. A wave with no window signal gives `null`. | `go/cmd/evolve/` | The report has no `base`. |
| AT8 | A fake gate runner takes 37 min on a fake clock, and a fake rerun on `main` takes 4 min. Each of the six paths emits one `HOST_COMPOSED_VERIFY` with `ms` = 37 min. The paths are `green` with `carried` true and false, `red`, `infra`, `main_red` and `fence_broken`. `attribution_ms` is 4 min for `red` and `main_red`. | `go/internal/core/` | No code and no timer exist. |
| AT9 | A fixture of 13 green, 4 red, 1 `main_red`, 1 `infra` and 1 `fence_broken` verifies gives p_int = 4/17, `n_pint` = 17 and `n_t` = 20. Reds in 3 of 13 cycles give `p_int_cycles` = 3/13. No verify gives `null`. | `go/internal/lanetime/` | No reader exists. |
| AT10 | Each of the four helpers of F15, with an injected process state, emits one `HOST_TEST_RUSAGE` with its `step` and the `source` of the scope. An unavailable rusage gives `usage=unavailable` and the same floor result. No scope gives no line and the same result. | `go/internal/core/`, `go/internal/phases/ship/` | No code exists. |
| AT11 | With the `integration` tag, a real `go test` of a fixture package with a CPU loop gives `user_s` at or above the CPU of the loop. | `go/internal/rusage/` | The package does not exist. This test also proves F9 on each host that runs it. |
| AT12 | A tally of five packages gives `uncacheable=5`, with `tags` 2, `hand_listed` 1, `impure` 1 and `unknown` 1. The five are: tagged, tagged and hand-listed, hand-listed, impure, and left out by the analysis. The floor recorder emits the tally with `gate=build-floor`. | `go/internal/phases/ship/` | The count has no split, and the floor recorder emits nothing. |
| AT13 | An AST check over the non-test files of `go/`. A T0 code constant appears only in its `const` line, in its `RegisterCode` call and as the `Code` value of a `signalcenter.Event` literal. A T0 code string appears only in a `const` line. A `lanetime` T0 constant appears only in `lanetime`. `lanetime.BaseOf` has callers only in `cmd_wave_latency.go` and in `cmd_stage.go`, where T2b adds the evidence reader of `evolve stage verify` (`cmd_stage.go:97`) for the flip of plan Q1. So the check bars each step decision (gates, admission, ship and routing), and not the stage flip that reads a verified shadow record. | `go/cmd/evolve/` | The guard does not exist. Probe in S1: the fixture `testdata/t0guard/reader.go` compares `e.Code == signalcenter.CodeShipWindowAcquired`, and the check must report one violation. Each later slice adds a probe for its own codes. |
| AT14 | An AST read of the `Code*` string constants of `lanetime`. Each one is registered (`signalcenter.IsRegistered`, `registry.go:97`). Each T0 code of a table in the test is in `lanetime` and has the module of section 5.1. | `go/cmd/evolve/` | The T0 codes are not in `lanetime` and not registered, so the test fails at run time. Probe: a misspelled code string in a fixture must turn it red. |
| AT15 | A fixture with 12 green verifies with `carried=true` and 13 `identical-rebase` ledger lines gives `citable` false for `composed_verify`. A second fixture has 13 green verifies with `carried=true`, 13 `identical-rebase` lines and one `identical-tree` line. It gives `skipped` 1, coverage 1.0 and `citable` true. | `go/internal/lanetime/` | No check exists. |
| AT16 | A window of 3 h holds three samples, one each hour, each with a target of 5. The first has live 3, `LOOP_ORCH_POOL_IDLE` and the cause `run_cap`. The second has live 4 and no idle code. The third has live 0, `LOOP_ORCH_POOL_IDLE` and the cause `operator_stop`. The reader gives `run_cap` 2.0, `operator_stop` 5.0, capacity 15, used 7, `unattributed_slot_hours` 1.0, `n` 2 and coverage 1.0. A second fixture with one idle signal with no cause gives coverage 0.5 and `citable` false. | `go/internal/lanetime/` | `lanetime` has no `base.idle`. |
| AT17 | Three load samples at 0 s, 15 s and 60 s have `load_per_core` 0.5, 1.0 and 2.0. The window is 0 s to 75 s, and `sample_s` is 15. The reader gives coverage 0.8, `max_gap_s` 45, p50 1.0, p90 2.0, max 2.0 and `citable` false. | `go/internal/lanetime/` | `lanetime` reads no sample file. |
| AT18 | Two cycles, and one of them has a ship PASS. Three measured `claude-tmux` calls each have input 10, output 20, cache write 30, cache read 100 and 60,000 ms. One `codex` call is not measured and has 120,000 ms. For `claude`, the reader gives `calls` 3, `fresh_tokens` 180, `tokens_per_ship` 180, `model_minutes_per_ship` 3.0, coverage 1.0 and `citable` true. For `codex`, it gives `fresh_tokens` `null`, `model_minutes_per_ship` 2.0, coverage 0 and `citable` false. With no ship, each per-ship value is `null`. | `go/internal/lanetime/` | `lanetime` has no `base.burn`. |
| AT19 | A cycle has three `build-floor` rusage lines and a lock wait of 4,000 ms. `cover` has user 2.0 s, sys 0.5 s and wall 10,000 ms. `selfcheck` has 1.0 s, 0.25 s and 5,000 ms. `pack` has 3.0 s, 0.25 s and 20,000 ms. The reader gives `cpu_total_s` 7.0 and a cycle floor time of 39 s. | `go/internal/lanetime/` | `lanetime` reads no rusage code. |
| AT20 | An AST check over the non-test files of `internal/core` and `internal/phases/ship`. Each `sysexec.Command` with the name `go` is in a helper of F15, or in an allow-list of commands that run no test of the floor. Each helper of F15 calls the scope of `rusage`. | `go/internal/core/` | The helpers of F15 do not call `rusage`, so the second assertion fails. Probe: a fixture with a new `go test` launch must turn it red. |
| AT21 | For each measure of section 6.1, a fixture with two markers and one matched T0 line gives coverage 0.5 and `citable` false. For `floor`, a third fixture has one `acquired` lock wait with its cover line and one `abandoned` lock wait with no cover line. It gives `markers` 1, coverage 1.0, `abandoned` 1 and `citable` true. | `go/internal/lanetime/` | No coverage rule exists. |
| AT22 | The composed gate runner sets `Cause` for each failed gate. A fake `make` that exits 1 gives `exit`. A fake `make` that prints `panic: test timed out after 10m0s` and then more than 20 lines, and exits 1, gives `timeout`. A context past its deadline gives `timeout`, a cancelled context gives `cancelled`, and a missing binary gives `start`. In each case `Status` stays `fail`, and `MissingComposedGates` gives the same list. | `go/cmd/evolve/` | `GateOutcome` has no `Cause`. |

Each slice keeps its changed functions at 100% coverage (inbox acceptance 5). A mutation probe for each emitter removes the emit line and must turn its test red.

The allow-list of AT20 holds the `go` commands of today that run no test of the floor. These are `go list` (`build_floor_reviewer.go:218`), `go tool cover` (`:308`), `go run` of `evolve` (`ship_recovery.go:555`) and `go test -list` of the task contract (`task_contract.go:339`).

## 9. Build slices

Each slice is one landing unit through the local landing of ADR-0177. Slice 1 builds the frame of the report, so slices 2 to 5 each add one measure and can run in parallel. Their files overlap only in three places, where each slice adds one entry: the reader files of `lanetime`, `cmd_wave_latency.go` and the code list of `signalcenter`.

S3 starts from an integration main that holds the verify-lock FIFO change (F23), because S3 changes the floor whose lock wait that change replaces. S1 does not depend on that change. It may start from `8c239d5e60`. S1 and the FIFO change edit three of the same files: `shipwindow.go`, `signalcenter/event.go` and `signalcenter/registry.go`. Each edit is small and additive. If the FIFO change lands first, S1 rebases onto it and regenerates `signal-codes.md`.

| Slice | Content | Tests | Protected surface | Consumer that waits |
|---|---|---|---|---|
| S1 | The ship window: D2 to D5, the reader, the `base` frame, D13 to D17, D22, the guards | AT1 to AT7, AT13, AT14, the `ship_window` row of AT21 | None | T2a, T2b |
| S2 | The composed verify: D6 to D8, D20, D23 | AT8, AT9, AT15, AT22, the `composed_verify` row of AT21 | None | T2a, T2b |
| S3 | The floor and scan rusage: D9, D10, D24 | AT10, AT11, AT19, AT20, the `floor` and `scan` rows of AT21 | Five files (F18) | T1 |
| S4 | The cache tally: D11, D25 | AT12, the `cache` row of AT21 | None | T3a |
| S5 | Idle by cause, load and burn by family: D12, D21 | AT16, AT17, AT18 | None | T5a, T1, plan Q2 |

S2 also changes `go/internal/ciparity/composedgates.go` and `go/internal/ciwatch/classify_source.go` for `Cause` and the one home of the timeout prefix (D20). Neither file is protected.

S3 is a console build of a protected surface. The argv pins of F18 and the FIFO pins of F23 must pass with no change. The lock wait of the floor keeps the guarantee that `integrity_surface.go:109` names after the FIFO change: a first-come first-served queue, never an unserialized run. S3 changes these files:

- `go/internal/rusage/` (new) and `go/cmd/testrusage/`: the reader and the scope (D10).
- `go/internal/core/build_handoff_floor.go`: the scope in `Failures` and `StaticFailures`.
- `go/internal/core/build_floor_reviewer.go` and `phase_bindings_selfcheck.go`: three helpers.
- `go/internal/phases/ship/repocontract.go`: `runGoTestJSONArgs`.
- `go/internal/phases/ship/ship.go`: the scope of the ship scan, at `:175`.

S4 changes only `scanshadow.go` and `scanshadow_enforce.go`, which are not protected (D25). S4 needs the scope of S3 for the floor tally, so the floor part of AT12 lands after S3. The ship tally of S4 does not need S3.

**The first slice (S1), small enough for one landing unit.** It lands after the FIFO change, or it rebases onto it (F23).

- `go/internal/shipwindow/shipwindow.go`: `OnAcquired` and `OnReleased` in `Options`; the calls in `Acquire` and `Release`.
- `go/internal/signalcenter/event.go` and `registry.go`: `CodeShipWindowAcquired` and `CodeShipWindowReleased`, with their documents.
- `go/internal/phases/ship/shipwindow_lease.go` and `go/internal/core/shipwindow_hold.go`: the two holders map the callbacks to signals.
- `go/internal/lanetime/read.go`, `cycle.go` and a new `base.go`: the reader, `BaseOf`, coverage, `citable`, the hold classes and the `null` rule.
- `go/cmd/evolve/cmd_wave_latency.go`: the `base` object and the text block.
- The tests AT1 to AT7, AT13, AT14 and the first row of AT21. The package notes of `shipwindow` and `lanetime`, and the generated signal-code list.

S1 closes the first red test of the plan: "A ship-window acquisition writes a signal with a start and an end time" (plan, section 6.1). S3 comes next, because T1 is next in the order of the plan and waits only on the floor CPU.

## 10. Guards

| Rule | Guard | State |
|---|---|---|
| No step decision (gate, admission, ship or routing) reads a T0 signal. Only the report and the stage-flip evidence reader of plan Q1 call `BaseOf`. | AT13, a static AST test over the source tree, with its probe | New in S1 |
| `lanetime` stays a leaf | `go/internal/lanetime/importgraph_test.go` | Exists |
| The code strings of `lanetime` match the registry | AT14, with its probe | New in S1 |
| Each new code is registered with its module | The registry tests of `signalcenter` | Exists for each registered code |
| No zero stands in for no data | AT7, AT9, AT18 | New in S1, S2 and S5 |
| A measure is cited only when citable | The `citable` field, coverage (section 6.1) and the checks (section 6.2) | New in S1 |
| Each `go test` launch of the four helpers of F15 is measured | AT20, with its probe | New in S3 |
| S3 does not move the floor argv or its lock wait | The argv pins of F18 and the FIFO pins of F23 | The argv pins exist. The FIFO pins land with the FIFO change. |
| A measure never changes a verdict | AT10, AT12 and AT22 assert the same result with and without the measure | New in S2, S3 and S4 |

## 11. Limits

- T0 measures the composed verify only where it runs today: in ship recovery, after a move of `main`. The sample holds only lanes that met a move of `main`. Synthesis.
- T0 gives no p_int for batches. T2b adds it from the verdict records of the local floor (D8).
- p_int is an upper bound until T2b adds a flake tolerance (section 6.3).
- Coverage sees only the steps that leave a marker (section 6.1). AT8 and AT20 cover the other steps in code, not in the data of a wave.
- A ship that passes on a path with no window lowers the coverage of `ship_window` (F21). If such a path is common, we revisit the marker.
- The rusage of a process holds only the children that it waited for. A test that leaves a child process after `go test` exits is not counted.
- `peak_rss_mb` is the peak of the largest single process of the tree, not the sum of the tree.
- T0 measures no CPU of the audit tier, of the composed verify or of the commit gate (T0-Q6).
- T0 does not measure the rerun of the floor reds on `main`. `baseattr.GoTestRunner` starts that `go test` through `sysexec.Capture`, which gives no process state (`base_red_floor.go:82-87`, `baseattr/runner.go:20-28`). So on a red floor, `floor.cpu_total_s` is a lower bound.
- The floor time of D24 holds no host work that is not a `go test` process, such as `go list` or `apicover`.
- The load series has one sample at each tick of the sampler. A stop of the loop process leaves a gap, and D21 allows a gap of up to 1% of the window.
- T0 gives no duration for each package. T0-Q5 names the source for T3c and T3d.
- A shadow of two waves shows the measures on that sample. It cannot prove that a rare event, such as a stop of the process during a hold, never biases a later wave. `abandoned_holds` makes each such event visible.

## 12. Open questions

### 12.1 Departures and owners

These points depart from the inbox item or the plan. Each has a recommendation. The operator or the owner of the named component decides. The ids start with `T0-`, so that they do not mix with the operator decisions Q1 and Q2 of the plan.

| Id | Question | Recommendation |
|---|---|---|
| T0-Q1 | The item asks for the duration of "a composed verify of the integration stage". The shadow stage runs none (F7). Does T0 measure the composed verify of ship recovery instead? | Yes (D6 to D8). At `local`, T2b reads the time and the outcome of each landing verify from the verdict records of ADR-0177, with no GitHub call. |
| T0-Q2 | The item names the `testrusage` hook for the floor CPU. Does the floor use the rusage of the `go test` process instead? | Yes (D9). The hook misses compile and link and blocks the test cache (F9). It stays for the `make` targets. |
| T0-Q3 | The item asks to store the `GODEBUG=gocachetest=1` text with each floor. Does T0 store the reason counts of the tally instead? | Yes (D11). Under `-count=1` the text is one constant line (F10). T3a adds the parser when a tier drops `-count=1`. |
| T0-Q4 | The plan lists size-weighted throughput with the source T0 (plan, section 8). The item does not. Who owns it? | A separate item. It needs a definition of the size of a ship first (research R13). |
| T0-Q5 | T3c and T3d need the host duration of each package. Who measures it? | T3d. One run of `make test-integration TEST_RUSAGE=1` gives it today through the hook (`go/Makefile:131-135`), with no T0 code. |
| T0-Q6 | The plan asks for CPU "per floor, audit tier and scan" (plan, section 5). T0 measures the floor and the scan. Who measures the audit tier? | T3b. Its D29 emits `HOST_TEST_RUSAGE` with `source=audit-tier` through the package `rusage` (`docs/architecture/throughput-t3b.md:313` in `dev/cl-10x-t3b-same-tree-reuse`). The audit tier needs a measured runner on a protected surface (F19). T0 gives the package `rusage` and the code. |
| T0-Q7 | The plan asks T0 for the flake rate of each package and the footprint share of lane pairs (plan, section 5, T2 row). T0 gives neither. Who measures them? | T2b, beside its flake tolerance and its footprint partitions. Until then, `p_int_cycles` is an upper bound (section 6.3). |
| T0-Q8 | The item and the plan acceptance ask for the measures "in the wave record". Does T0 write signals to the run dirs instead? | Yes (D1). The report derives each number from the run dirs, so a wave that stops early keeps its data (section 4). |
| T0-Q9 | The local floor of ADR-0177 runs `go test` through its tier table. Who measures its CPU? | The local-first plan. Its tier runner calls `rusage.Of` and emits `HOST_TEST_RUSAGE` with `source=local-floor`. T0 gives the package and the code. |
| T0-Q10 | Inbox acceptance 2 defines p_int as "failed composed verifies over all composed verifies". D7 leaves out `main_red`, `infra` and `fence_broken`, and the rule of plan Q1 reads `p_int_cycles`. Does T0 depart from the item text? | Yes (D7). A red that `main` owns, a timeout of the host and a broken fence are not reds of the change (F5, F6, F17). A change that is verified again then counts more than once (F6). `p_int` for each verify stays in the report beside `p_int_cycles`. |

### 12.2 Review findings answered in a different way

The critic review of 2026-12-01 gave eleven findings. This revision applies each one. The table lists the five points where it uses a different method from the suggested fix, with the evidence.

| Finding | Suggested fix | This spec | Evidence |
|---|---|---|---|
| Coverage: the marker of `ship_window` | A `ship` dispatch, or a recovery hold | A `ship` span with the verdict PASS | Three ship paths return before the window (F21). A recovery hold is itself a T0 line, so it cannot be a marker. |
| Coverage: `fence_broken` | Its own marker | No new marker. AT8 and a mutation probe cover it. | A second new emit at the same site comes from the same change, so it is not independent (F16). |
| Floor plumbing | Pass the center and the cycle into `RepoContractPackFn` | One `rusage.Scope` in the context (D9, D25) | Three callers of the type change (D9). The scan shadow already travels in the context (`scanshadow.go:95-102`). |
| p_int: infra reds | Split by `GateOutcome.Status` | A new field `Cause`; `Status` stays `fail` (D20) | `Status` is only `pass` or `fail` today (F17). |
| Open holds | An end marker from `loop.exit` or a lost loop | The process id rule of the run dir (D22) | The lane exit event has no cycle, and no log holds a lost loop (F22). |

### 12.3 Open findings of the second review

The second review of 2026-12-01 gave 3 HIGH, 8 MEDIUM and 4 LOW findings. Round 3 fixes the 3 HIGH findings. It also fixes the small findings that a sentence or a field fixes:

- the AT13 probe and the second caller of `BaseOf` (AT13, section 10);
- the floor rerun on `main` (section 11);
- `by_holder` (section 5.6, AT6);
- the owner of the audit tier (T0-Q6) and the open list of `source` (section 5.1);
- the landing unit (sections 7 and 9);
- the `T0-` ids and the departure T0-Q10 (section 12.1);
- the worked example and the path of the sample file (section 5.5, D12, D16).

The four MEDIUM findings below stay open. Each needs a decision that another spec shares, so this round does not change them.

| Finding | Conflict | Next step |
|---|---|---|
| The source of T and p_int at the integration site | D8 says that T2b reads the verdict records. T2b emits `HOST_COMPOSED_VERIFY` with `site=integration` and asks T0 for it (`throughput-t2b.md:275`, R-T0.1 at `:514`). | The owners of T0 and T2b choose one source and record it in D8, before S2 starts. |
| The schema of `SHIP_SCAN_SHADOW_TALLY` | D11 and D25 against T3a D27 (`throughput-t3a.md:384`), which uses the reason names of its list S and other emit paths. | One spec owns the code, and the other cites it. S4 waits for that choice. |
| The burn of the `agy` families is not citable | In wave 194, `agy` has 25 measured calls of 30, and `agy-claude` 0 of 3 (section 5.5). | File an item for the cause of `usage_status=unavailable`. Decide if `model_minutes`, which needs only `duration_ms`, gets its own coverage. S5 waits for that decision. |
| The scope and the time of each gate of a composed verify | The runner scopes `test` and `apicover` to the changed packages (`cmd_composition_wiring.go:125-131`). T2a D9 adds a time for each gate at the same site. | Add `scope` and a time for each gate to `HOST_COMPOSED_VERIFY`, and agree with T2a that it reads them. S2 waits for that agreement. |
