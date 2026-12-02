# Throughput T5c: a new slot opens only while the fitted X(N) curve still rises, and slot 6 waits for runners and a seat plan

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T5c, sections 4, 5, 6.1, 6.2, 7, 8 and 10. The plan is in the worktree `cl-throughput-10x-rb1`, not yet on `main`. Research: `docs/research/pipeline-throughput-10x-2026-11.md`, findings F5.2, F5.3 and P5.1 to P5.4.
>
> Inbox item: `throughput-t5c-slot-ramp`, created 2026-11-30T15:48:22Z. It is in the console queue as `console-queue/10x-items/throughput-t5c-slot-ramp.json`, not in `runtime/.evolve/inbox`. §9 quotes its rows.
>
> ADR: none. T5c changes no landing rule. Plan decision D10 decides the ramp, and operator decision Q2 gates each slot above 5 (§1).
>
> Spend figure: `docs/architecture/throughput-t5b.md` §6 (worktree `cl-10x-t5b-linux-runners`) is its one home. It holds each price, the cost per ship and per month, and the seat count of each LLM family. T5c holds no copy of them (§6).
>
> Local substrate: ADR-0177 `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md` (worktree `cl-local-first-s1b`, proposed). GitHub receives only official releases. So no GitHub-hosted runner and no remote GitHub CI run serves T5c between releases, and each measure of T5c is local.
>
> Sibling specs, not yet on `main`: `docs/architecture/throughput-t0.md` (worktree `cl-10x-t0-measurement`), `docs/architecture/throughput-t5a.md` (worktree `cl-10x-t5a-continuous-admission`, slice S1 built and staged), `docs/architecture/throughput-t5b.md` (worktree `cl-10x-t5b-linux-runners`), `docs/architecture/throughput-t3b.md` and `docs/architecture/throughput-t3d.md`. Parent design: [wave-orchestrator](wave-orchestrator.md) §7. Evidence rules: [ADR-0167](adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) and [shadow-stage-contract](shadow-stage-contract.md).
>
> **Status:** proposed, revision 2 (2026-12-01). §14 lists the changes from the round-1 review. This file has no code. Each new type, field, signal code, constant and policy key below is a design name.
>
> **Terms used throughout:**
>
> - **Width, w:** the slot count that the pool holds. Until slice S4, the ramp reads it from the field `target` of the `LOOP_ORCH_*` signals. `target` is `p.cfg.Target` (`go/internal/fleet/pool.go:199`). The pool holds the lower of `Target`, `Concurrency` and `Window()` (`:146-149`, `:229-234`). On the record the two values are equal (K13). S4 records the held width (AT26).
> - **Live, N:** the count of lanes that run at one moment, the field `live` of the same signals.
> - **X:** ships per wall-clock hour. A ship is a `ship` span of a cycle with the verdict PASS.
> - **Full-width time:** the hours when the live count equals the width.
> - **Point:** one wave and one width, with its full-width hours and the ships that land in those hours.
> - **USL:** the Universal Scalability Law, X(N) = λN / (1 + α(N−1) + βN(N−1)) (research P5.2).
> - **Ceiling:** the highest width that the operator approves. In slice S1 it is `FleetConfig().SizedWidth()`, which is `fleet.count` while `fleet.concurrency` is not set.
> - **Seat:** one subscription account of an LLM family, with its own weekly window.
> - **Burn, b:** the share of one weekly window of a family that one ship uses.
> - **Open, hold, close:** the three answers of the ramp: add one slot, keep the width, or remove slots.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Options, scored](#4-options-scored)
5. [The design](#5-the-design)
6. [The spend inputs of the ramp](#6-the-spend-inputs-of-the-ramp)
7. [Shadow measurement and the enforce bar](#7-shadow-measurement-and-the-enforce-bar)
8. [Rollback](#8-rollback)
9. [Red-first acceptance tests](#9-red-first-acceptance-tests)
10. [Build slices](#10-build-slices)
11. [Requirements on the sibling components](#11-requirements-on-the-sibling-components)
12. [Limits](#12-limits)
13. [Open questions](#13-open-questions)
14. [Revision 2: the round-1 findings](#14-revision-2-the-round-1-findings)

## 1. Request

The inbox item gives the gap: "A blind slot count meets the USL ceiling and the quota ceiling. The weekly LLM window stood at 61% in one reading, and the burn per ship is not measured."

It gives the fix: "Fit a curve of X(N) from LOOP_ORCH samples. Open one more slot only while the fitted curve still rises and p90 floor time holds. Record the burn of each model family per ship. The slot count is a value in .evolve/policy.json, with no feature flag and no environment control value."

Plan decision D10 says: "Width grows one slot at a time while the USL curve rises. Linux runners and a seat plan come before slot 6."

On 2026-11-30 the operator approved no new spend, and kept each slot above 5 blocked (plan §10, Q2). Operator decision Q2 of 2026-12-01 answers yes to width above 5 slots and to Linux runners, in a narrow form. The console records it in its queue, in the row of 2026-12-01T02:57:32Z of `console-queue/decisions.tsv`. The plan does not record it yet (R-P.2).

- The design of T5b and T5c goes ahead now.
- No spend starts until the operator confirms a concrete figure.
- The figure gives the cost per ship and per month, and the seat and quota plan of each LLM family.
- The record says: "the runner/seat spend figure returns with the T5b design for a one-line confirm before any spend". So T5b §6 gives the figure, and T5c gives no second copy (§6).

The decision opens the design only. A build of slice S1 spends nothing, but it waits for an operator go (§10.1).

ADR-0177 keeps the loop stopped until lanes land locally (its decision 19). So the first slice must work on the recorded history, with no live wave.

## 2. Goals

| Goal | Measure | Today | Target |
|---|---|---|---|
| G1 | Slots that one decision opens | No ramp. The operator sets `fleet.count` by hand. | 1 at most. A close to a lowered ceiling can remove more. |
| G2 | Opens with a valid fit and a gain of 5% or more | No fit | Each open |
| G3 | Opens above 5 while T5b does not enforce, or while no seat plan covers the slot | Not applicable | 0 |
| G4 | The X of the spend figure comes from a fit | T5b §6.1 uses the plan projection of X. | `Fit.X` of each valid record, from S1 |
| G5 | Changes of width, admission or a reading of today in the first slice | Not applicable | 0 |
| G6 | Steps of a rollback | Not applicable | One value in `.evolve/policy.json`. No lane stops. |

G3, G5 and G6 are safety goals. They hold from the first slice that wires them. G1 and G2 are the rule of plan D10.

## 3. The problem, with measured evidence

Each finding has a source. "Synthesis" marks our inference. The ids K1 to K19 do not clash with the plan ids F and P. They also do not clash with the ids M, B, D and L of the sibling specs. Each time in this section is UTC.

**K1** The pool ran at three widths. A count of the field `target` of the `LOOP_ORCH_*` signals in `.evolve/signals.ndjson` of the runtime (jq, 2026-12-01) gives this:

| Period | Width | Samples |
|---|---|---|
| 2026-10-18 to 2026-11-14 | 4 | 1,554 |
| 2026-11-14 to 2026-11-21 | 8 | 829, plus 18 on 2026-10-18 |
| 2026-11-21 to 2026-11-30 | 5 | 429 |

*Implication:* the record holds three widths. But each width belongs to a different period of the code and of the inbox.

**K2** `evolve wave latency --wave N` in the runtime (2026-12-01) gives the slot line of each wave. The ships are the lines of `.evolve/ledger.jsonl` with kind `phase`, role `ship` and exit code 0. W is the lane time of the wave over its ships.

| Waves | Width | Average live | Window hours | Ships | X | W |
|---|---|---|---|---|---|---|
| 176 to 185 | 8 | 3.31 | 96.15 | 101 | 1.05 | 3.20 |
| 186 to 195 | 5 | 3.56 | 122.47 | 91 | 0.74 | 5.18 |
| 182 | 8 | 5.51 | 5.56 | 7 | 1.26 | 4.32 |
| 183 | 8 | 5.27 | 9.23 | 10 | 1.08 | 5.77 |
| 185 | 8 | 7.25 | 8.61 | 4 | 0.46 | 15.53 |

Here X is the ships over the wave window. For wave 194 it gives 16 / 31.19 = 0.51. The plan value 0.60 is S·U/W from the same wave, with U as the share of slot-hours used (F1.1). The one home of the identity and of U is [loop-eval section 3.3](loop-eval.md#33-the-throughput-identity). There U counts lane-hours, so S·U/W gives the same 0.51 as this table, and the section explains the difference.

*Implication:* at width 8 the pool averaged 3.31 live lanes, fewer than at width 5. A higher count did not give more live lanes. The one wave near full width 8 (wave 185) had the lowest X and the highest W. Synthesis.

**K3** Over the 20 waves of K2, W runs from 1.09 lane-hours per ship (wave 177) to 15.53 (wave 185).

*Implication:* the task mix and the rework of each wave move X more than the width does. A comparison of X across periods compares different work. Synthesis.

**K4** A read-only join gives X at each live count. It joins the `live` field of each sample with the ship times of K2, from 2026-11-14 to 2026-11-30. It leaves out each gap above 6 h between two samples (89.54 h in all).

| N | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 |
|---|---|---|---|---|---|---|---|---|
| Hours | 78.04 | 39.87 | 22.20 | 24.14 | 86.68 | 4.43 | 4.47 | 9.95 |
| Ships | 41 | 41 | 28 | 27 | 78 | 6 | 6 | 1 |
| X | 0.53 | 1.03 | 1.26 | 1.12 | 0.90 | 1.36 | 1.34 | 0.10 |

*Implication:* X does not rise from N = 3 to N = 7. A fit over these points measures something other than the width. Synthesis.

**K5** Most low-N time is quota time, not drain time. The same join leaves out each drain: the time from an idle signal with a cause `run_cap`, `operator_stop`, `system_halt` or `disk_floor` to the next launch. N = 1 still has 55.58 h, with 28 ships (X 0.50). The cause of the last idle signal splits those hours:

| Cause of the last idle signal | N = 1 hours | N = 2 hours |
|---|---|---|
| `bench` | 31.40 | 13.52 |
| `family_held` | 9.84 | 14.22 |
| `supply_empty` | 8.23 | 0 |
| `admission_refused` | 6.11 | 1.87 |

*Implication:* 41.24 of the 55.58 h at N = 1 (74.2%) came after a family bench or a family hold. A point at a low live count measures the pool under a quota hold, not the effect of the width. Synthesis.

**K6** The quota already costs slot time at 5 slots. `evolve quality show --scope wave --json` (PQ8, 2026-12-01) gives these idle slot-hours by cause: wave 192 `bench` 38.05, wave 187 `family_held` 12.21 and wave 190 `family_held` 4.50. That is 54.76 of the 175.79 idle slot-hours of waves 186 to 195 (31.2%, T5a M11).

**K7** The `agy` family runs out of its weekly window in a few days. The readings of `.evolve/usage-history.ndjson` (2026-12-01) for the window "GEMINI MODELS" show three rises. Each time is UTC, also where the file writes the time with the offset +08:00:

| Low reading | High reading | Time between |
|---|---|---|
| 2.31% at 2026-11-07T12:59Z | 99.3% at 2026-11-09T20:49Z | about 2.3 days |
| 12.71% at 2026-11-14T16:12Z | 98.88% at 2026-11-17T06:05Z | about 2.6 days |
| 1.04% at 2026-11-26T12:09Z | 99.91% at 2026-11-28T23:46Z | about 2.5 days |

The window "CLAUDE AND GPT MODELS" of `agy` (family `agy-claude`) reads 100% at each of the 15 readings from 2026-11-28T20:38Z to 2026-11-30T13:14Z. `.evolve/cli-health.json` benches `agy` with the evidence "GEMINI MODELS week window 100% used" (2026-11-30T13:14Z).

*Implication:* at 5 slots, `agy` carries lanes for less than half of each week. An added slot gets no `agy` quota. Synthesis.

**K8** The `claude` burn per ship is about 0.75% to 1.20% of one weekly window. The readings of the window "all models" in `.evolve/usage-history.ndjson` give the last reading of each window. The ships are the ledger lines of K2 inside each window (jq, 2026-12-01):

| Window | Last reading | Ships | Burn per ship |
|---|---|---|---|
| 2026-11-15T13:00Z to 2026-11-22T13:00Z | 95% at 2026-11-22T12:19Z | 126 | 0.75% |
| 2026-11-22T13:00Z to 2026-11-29T13:00Z | 78% at 2026-11-29T10:07Z | 65 | 1.20% |
| 2026-11-29T13:00Z to the reading (a part) | 27% at 2026-11-30T13:27Z | 14 | 1.93% |

`.evolve/usage-windows.json` keys each entry by CLI (`go/internal/usageprobe/windows.go:41`), and it holds one `claude` entry. So each reading comes from the one account that the probe reads. A reading counts each use of the account, so each burn value is an upper bound of the lane burn. Synthesis.

**K9** The T0 spec gives the burn of wave 194 from `llm-calls.ndjson` (T0 spec §5.5). The family `claude` used 21,977,530 fresh tokens, 330,191,746 cache-read tokens and 1,748.81 model minutes for 16 ships. That is 1,373,595.6 fresh tokens and 109.30 model minutes per ship. The family `agy` is not citable: 25 of 30 calls have a measured usage.

**K10** A fit over points from different periods has no valid answer. The join of K4 over 2026-10-18 to 2026-11-30 gives full-width time by width:

| Width | Full-width hours | Ships | X |
|---|---|---|---|
| 4 | 99.90 | 112 | 1.121 |
| 5 | 69.97 | 60 | 0.857 |
| 8 | 9.95 | 1 | 0.100 |

A Poisson maximum-likelihood grid fit of the USL to these points puts β at the top of the grid. The grid holds α from 0 to 1 and β from 0 to 20. The fit gives λ = 66.5 ships per hour and a peak N* of 0.22. Synthesis (an awk grid, 2026-12-01).

*Implication:* the fit must refuse a result with β at the top of its grid. It must take its points from one window of waves only.

**K11** For a count of k ships, the variance of the log of the rate is 1/k. So the standard error of a log rate ratio is the square root of 1/k1 + 1/k2 ([statsmodels, `confint_poisson_2indep`](https://www.statsmodels.org/v0.14.4/generated/statsmodels.stats.rates.confint_poisson_2indep.html); [SAS, the STDRATE procedure](https://support.sas.com/documentation/cdl/en/statug/66103/HTML/default/statug_stdrate_details01.htm); both read 2026-12-01).

A gain of 20% is ln 1.2 = 0.182. A one-sided 95% bound above 0, with equal counts, needs k ≥ 2 × 1.645² / 0.182², or 163 ships at each width. At the full-width X of width 5 (0.857, K10), 163 ships take about 190 hours. A gain of 10% needs about 596 ships at each width. Synthesis.

*Implication:* at today's ship rate, one trial cannot prove a 20% gain in less than about eight days. The fit pools each width into two shape parameters, so it needs fewer ships at each width. Each width still needs a floor of ships. A floor of 25 ships gives X a standard error of 20% (1/√25).

**K12** The code sets the width from `fleet.count`.

- `FleetConfig` takes `Count` from `fleet.count`, and `Concurrency` defaults to `Count` (`go/internal/policy/fleet.go:177-190`). `SizedWidth` is the lower of the two (`:164-170`).
- The pool limit is `min(Target, Concurrency)` (`go/internal/fleet/pool.go:146-148`). The width is `max(1, min(limit, Window()))` (`:229-234`).
- The default run cap is 4 × `fleet.count` (`go/internal/policy/fleet_orchestrator.go:66`, `:131`).

*Implication:* a width above 5 today needs a higher `fleet.count`, and that raises the run cap too. T5c keeps `fleet.count` as the base, and adds its own ceiling from slice S5.

**K13** The adaptive window narrows the width below the count. It adds 1 for each clean landing and halves on a conflict, between `window.min` and the sized count (`go/internal/orchestrator/window.go:34-81`). A host-pressure ceiling caps it (`SetCeiling`, `:54-56`). The live policy sets `fleet.concurrency` to null, `window.start` 5, `window.min` 4 and `adaptive.stage` `shadow` (`.evolve/policy.json` of the runtime, 2026-12-01). The stream holds 0 `LOOP_ORCH_WINDOW` signals (grep, 2026-12-01).

*Implication:* the window never raises the width above the count. It reacts to landings and to host load, not to X. It stays as a guard below the ramp. On the record it never narrowed the pool, so `target` equals the held width there.

**K14** `evolve wave capacity --width N` admits a width when the lock timeouts for each cycle stay under a bound (`go/cmd/evolve/cmd_wave_capacity.go:38-86`, `:99-120`). The bound defaults to 2.0 (`go/internal/policy/fleet_capacity.go:17`, `:63-76`). The check is a flip precondition from width 12 only (`:18`, `:78-83`).

*Implication:* a host-lock bound for a width exists. The ramp reuses it as one check, and does not write a second one.

**K15** The readers that S1 needs exist in part.

- `lanetime.ReadStream` takes each `LOOP_ORCH_*` signal with `live` and `target` as a slot sample (`go/internal/lanetime/read.go:190-209`, the prefix test at `:197`).
- `lanetime.WaveInput` carries the cycles, samples and marks of one wave (`go/internal/lanetime/check.go:35-43`).
- `evolve wave latency --check` builds one `WaveInput` for each wave record with `wave.BoundsOf` (`go/cmd/evolve/cmd_wave_latency_check.go:66-82`). It emits its record through `newRoleSignalCenter` (`:121`).
- `lanetime` imports only the standard library, and a test guards it (`go/internal/lanetime/importgraph_test.go:11-32`). The test parses the files of its own directory only.
- `usageprobe.WeekUsed` gives the week percent of each family (`go/internal/usageprobe/week_used.go:12-29`).

*Implication:* S1 needs one new reader of ship rates in `lanetime` and one new leaf for the fit. It writes its record as the latency check does.

**K16** `budgethistory.Collect` gives the median cycle duration and the median gross tokens for each cycle, not for each ship (`go/internal/budgethistory/budgethistory.go:18-25`, `:27-62`). `quotastate.QuotaState` gives the buckets of one family (`go/internal/quotastate/quotastate.go:27-47`), and `usageprobe` reads it (K15).

*Implication:* X needs ships per wall hour at each width, and burn needs a share for each ship. `budgethistory` gives neither, so T5c does not change it. The T0 measure `base.burn` is the home of the burn per ship (T0 D12).

**K17** T5b §6 holds the prices of the runner hosts and of the LLM seats, each with its date (T5b §6.2 and §6.4). It also holds the seat count of each family at each X (T5b §6.4) and the rows that the operator confirms (T5b §6.5). Revision 1 of this spec held a second copy of prices and seats, with a different seat model. Revision 2 removes it.

*Implication:* each cost and each seat count in this spec is a link to T5b §6. A price change has one home.

**K18** The host has 14 cores. Its 15-minute load average reached 37.73 in wave 194 (F1.7). The plan says that at 6 ships per hour "about 29 cores are needed against 14" (plan §6.2, T5b).

*Implication:* the host cannot carry a sixth lane of today's test load. Linux runners come first (D10).

**K19** The protected surface holds `/go/internal/gateregistry/`, `/go/internal/stageevidence/` and `/go/internal/policy/stage_keys` (`go/internal/guards/integrity_surface.go:270`, `:271`, `:274`). It also holds `/go/internal/repocontract/repocontract.go` (`:287`). That file lists each test that reads the whole tree. `TestPackages_HoldEveryTestThatReadsTheWholeTree` fails on a tree-reading test that the list does not name (`go/internal/repocontract/packages_test.go:16-27`). The detector marks a test that climbs to the module root (`go/internal/repocontract/packages_detector_test.go:18-28`).

T5a slice S1 adds one row to that list (`git diff --cached` in `cl-10x-t5a-continuous-admission`), and the operator approved that protected diff on 2026-12-01 (`console-queue/decisions.tsv`). The surface holds no fragment for `lanetime`, `signalcenter`, `usageprobe`, `slotramp`, `fleet` or `cmd_wave_*.go` (grep, 2026-12-01).

*Implication:* a first slice with no stage key and no test that reads the whole tree changes no protected file.

## 4. Options, scored

| Option | What it does |
|---|---|
| O1. A fit over live counts | Fit the USL to X at each live count N, over all time. This is the plan text, read literally. |
| O2. A fit over full-width points, with width trials | Fit the USL to full-width points of one window of waves. The ramp sets the width. Each open is a trial that the next fit keeps or closes. |
| O3. Resource headroom | No fit. Open a slot when each resource has room for one more lane: CPU, the quota of each family and the lock timeouts (K14). |
| O4. The adaptive window above the count | Let the window of K13 grow above `fleet.count` on clean landings. |
| O5. The operator count | Keep today: the operator edits `fleet.count` from the readings. |

Each score is from 1 (bad) to 5 (good). The scores are our judgment. The reasons are below the table.

| Criterion | O1 | O2 | O3 | O4 | O5 |
|---|---|---|---|---|---|
| C1 Measures X, as plan D10 asks | 4 | 5 | 1 | 2 | 2 |
| C2 Resists the confounds of K3 to K5: period, task mix, quota and drains | 1 | 4 | 4 | 2 | 2 |
| C3 Shadow runs the decision of enforce | 5 | 4 | 5 | 2 | 1 |
| C4 Cost before the first evidence: spend and lost ships | 5 | 3 | 5 | 4 | 5 |
| C5 Size of change | 4 | 3 | 3 | 4 | 5 |
| C6 Safety: one slot at a time, the slot-6 gate and a one-value rollback | 3 | 5 | 3 | 1 | 2 |
| C7 Reuse of the parts that exist | 3 | 4 | 5 | 5 | 5 |
| **Total** | **25** | **28** | **26** | **20** | **22** |

**Why each score.**

- **O1.** It is cheap and runs in shadow. But 74.2% of the hours at N = 1 follow a quota hold (K5), and X does not rise from N = 3 to N = 7 (K4). The curve then mixes the quota into the effect of the width.
- **O2.** Full-width time leaves out the quota and drain time of K5. The window of waves and the trials keep the points in one period (K3, K10). It costs a trial at each step. The floor of 25 ships takes about two waves (K2, K11). Shadow can fit, but it cannot run a trial.
- **O3.** K6, K7 and K14 give real limits. But it cannot see a cost that no meter shows, for example more merge conflicts at a higher width. Plan D10 rejects a blind count.
- **O4.** The window reacts to clean landings (K13). Wave 185 ran near full width 8 with a W of 15.53 (K2). The window has no slot-6 gate, and it has no ramp stage to run in shadow.
- **O5.** The count went from 4 to 8 to 5 with no fit (K1). It costs no code, but it gives no evidence and no shadow.

**Why O2 wins.** It is the only option that measures X and controls the confounds. It also takes the checks of O3 as vetoes: quota, the p90 floor time and the lock timeouts. So the chosen design is O2 with the checks of O3.

**What changes our mind.**

- If the probe of slice S4 cannot reach three widths with 25 ships each in four waves, we drop the fit. We then use O3 with the operator count (O5).
- If T5a does not enforce, full-width time stays short. We then keep the ramp in shadow and report its fit only.

## 5. The design

### 5.1 Overview

The ramp reads the last ten waves. It builds the full-width points, fits the USL and runs one pure decider. The decider gives open, hold or close, with the rule that decided and the result of each check. Slice S1 writes the answer as one `LOOP_RAMP_DECISION` record and changes nothing. From slice S2, the record comes at each wave boundary. From slice S5, at enforce, the next pool starts at the width of the decision.

```mermaid
flowchart TD
  A["wave store: the last 10 waves"] --> B["lanetime.ShipRates: hours and ships by width and live count"]
  B --> C["the points: live equals width, 1 h or more"]
  C --> D["slotramp.FitUSL: Poisson likelihood on a fixed grid"]
  D --> E{"slotramp.Decide"}
  Q["checks: ceiling, slot-6 prerequisites, p90 floor time, quota, lock timeouts"] --> E
  E --> R[("LOOP_RAMP_DECISION record: next, rule, checks, fit")]
  E -->|"enforce, from S4 and S5"| P["the next pool starts at the width of the decision"]
  E -->|"S1 to S3"| N["no change of width"]
```

### 5.2 The points

The reader is `lanetime.ShipRates(in WaveInput) []Rate`. A `Rate` has `Width`, `Live`, `Hours` and `Ships`. Each row is one pair of width and live count inside one wave.

- **Samples.** The reader takes the samples of the wave PID through `lanetime.WaveSamples` (`go/internal/lanetime/slots.go:59-64`), as the latency check does (K15). A wave with no `ended_at` ends at its last sample (`slots.go:66-71`). Wave 195 is such a wave (`runtime/.evolve/waves/wave-195.json`, 2026-12-01).
- **Hours.** Each sample holds until the next sample inside the wave window, as `SlotUse` counts it (`go/internal/lanetime/slots.go:30-47`). The reader drops no gap between two samples. K4 and K10 left out each gap above 6 h, so the verb does not give their hours exactly (§12).
- **Ships.** Each `ship` span with the verdict PASS counts once. It counts at the width and the live count of the last sample at or before the end of the span.
- **A point.** A row with `Live` equal to `Width` and `Hours` of 1.0 or more is a point. The floor of 1.0 h drops short transients. It is our judgment.

T5a gives X(N) for each live count (T5a §6). That X(N) is the sum of the rows of one live count over the widths. So one reader serves both specs (R-T5a.1).

### 5.3 The fit

`slotramp.FitUSL(points []Point) Fit` is a pure function. The ships of a point are a Poisson count with the mean λ · hours · C(w), where C(w) = w / (1 + α(w−1) + βw(w−1)).

1. For a fixed α and β, the best λ has a closed form: `λ = Σ ships / Σ (hours × C(w))`.
2. The fit walks a fixed grid of α and β. The steps are 0.005 for α and 0.0005 for β, each from 0 to 1.
3. It keeps the pair with the highest likelihood. A tie goes to the lower α, then to the lower β.
4. The peak N* is the square root of (1 − α) / β, when β is above 0. When β is 0, `Peak` is 0. So the peak is never NaN and never infinite, also at α = 1 (the fixture "Flat").

The validity rules apply in this order:

| Order | Rule | Condition | Result |
|---|---|---|---|
| 1 | drop | the points of one width hold fewer than 25 ships in all | the points of that width leave the fit |
| 2 | `few_widths` | fewer than 3 widths remain | the fit is not valid |
| 3 | `few_points` | fewer than 6 points remain | the fit is not valid |
| 4 | `fit_at_bound` | β is 1, the top of its grid | the fit is not valid |
| 5 | `valid` | each other case | the fit is valid |

Rule 2 comes before rule 3 because the width count names the missing input. Only the probe of S4 or a trial gives points at a new width, and more points at one width cannot fix it. The order also makes the record of today independent of the count of points (§10.1).

`FitUSL` applies rules 1 to 3 before it walks the grid. When rule 2 or rule 3 matches, it does not walk the grid. It returns a `Fit` with these values:

- `Valid` is false.
- `Reason` is `few_widths` for rule 2, or `few_points` for rule 3.
- `Lambda`, `Alpha`, `Beta` and `Peak` are 0. So `Fit.X` gives 0 at each width.
- `Points`, `Widths` and `Ships` count the points that remain after rule 1.

Rule 4 applies after the walk, so a `fit_at_bound` fit keeps the values of the walk.

α = 1 is valid. It is the edge of the USL domain: full serialization, C(w) = 1 and a flat curve. Only β has an open upper side, so only β at the top of its grid makes a fit invalid.

Each value below comes from a Python run of this grid, with the tie rule of step 3 (2026-12-01):

| Fixture | Points | Poisson fit | Least squares on X | Result |
|---|---|---|---|---|
| AT1 | λ 0.3, α 0.05, β 0.002, widths 2 to 7, 200 h each; ships 114, 162, 204, 242, 275, 303 | α 0.050, β 0.0020, λ 0.2999 | α 0.050, β 0.0020, λ 0.2999 | `valid`, 6 points |
| AT1b | the points of AT1 at widths 2 to 6, plus width 6 with 1.0 h and 4 ships | α 0.060, β 0.0005, λ 0.3031 | α 0, β 0, λ 0.3647 | `valid`, 6 points |
| AT3 | the points of AT1 at widths 2 to 6 | no walk: α 0, β 0, λ 0. A walk gives α 0.050, β 0.0020, λ 0.3000. | no walk | `few_points`, 5 points |
| Flat | X = 1.0 at widths 3, 4 and 5, two points of 50 h each | α 1.000, β 0, λ 1.000; X(4) = X(5) = 1.000 | the same | `valid`, gain 0 |
| Bound | widths 2, 3 and 4, two points each: 20 h with 40 ships, 50 h with 30 ships, 100 h with 15 ships | α 0, β 1.0000, λ 1.2971 | α 0, β 1.0000, λ 2.2643 | `fit_at_bound` |

AT1 has one point at each of 6 widths, so rule 3 passes. The ships of width 7 are the mean of the curve, 303.47, rounded. On AT1 the two fits agree, because the data has no noise and equal hours.

AT1b uses only the five points of AT1 at widths 2 to 6, so its values stay the values of revision 2. AT1b adds one short point. Least squares weighs it as much as a point of 200 h, so the two fits separate. "Least squares on X" minimizes Σ (ships / hours − λ·C(w))² on the same grid, with λ = Σ X·C / Σ C².

The worked examples:

- K10: width 8 holds 1 ship, so rule 1 drops it. Widths 4 and 5 remain, so rule 2 `few_widths` decides (AT2).
- The window of waves 186 to 195: each point has width 5 (K1, K2). So rule 2 `few_widths` decides, whatever the count of points.
- The fixture "Bound": X falls faster than the grid can follow, so β is 1 and rule 4 `fit_at_bound` decides (AT2).
- The fixture AT3: the five points of AT1 at widths 2 to 6. They hold 5 widths but only 5 points, so rule 3 `few_points` decides (AT3).

In the examples of K10, of the window and of AT3, `FitUSL` does not walk the grid. λ, α, β and the peak are 0.

### 5.4 The decider

```go
package slotramp

type Point struct {
    Width int
    Hours float64
    Ships int
}

type Fit struct {
    Valid   bool
    Reason  string
    Lambda  float64
    Alpha   float64
    Beta    float64
    Peak    float64
    Points  int
    Widths  int
    Ships   int
}

func FitUSL(points []Point) Fit

func (f Fit) X(width int) float64

type Status string // pass, fail, unmeasured

type Input struct {
    Width     int
    Base      int    // FleetConfig().SizedWidth()
    Ceiling   int    // SizedWidth() in S1; fleet.ramp.max from S5
    Fit       Fit
    Floor     Status // the p90 floor time holds
    Quota     Status
    Capacity  Status // FleetConfig.AdmitWidth for Width+1
    Runners   bool   // T5b enforces
    SeatPlan  bool   // the seat plan covers Width+1
}

type Check struct {
    Name   string
    Status Status
}

type Decision struct {
    next   int
    rule   string
    gain   float64
    checks []Check
}

func Decide(in Input) Decision

func (d Decision) Next() int
func (d Decision) Rule() string
func (d Decision) Gain() float64
func (d Decision) Checks() []Check
```

The fields of `Decision` are unexported. Only `Decide` sets them, and the compiler refuses a write from another package. So no guard reads the whole tree to find a second construction site (SR19, AT11). `Checks` returns a copy.

The gain is X(w+1) / X(w) − 1 on the fitted curve. `Fit.X(w)` is 0 for each w below 1. At α = 1 the formula gives 0/0 at w = 0, so this case is necessary. When the fit is not valid, or X(w) is 0, the gain is 0. So the gain is never NaN, and `--json` can encode the record: `encoding/json` refuses NaN with an `UnsupportedValueError` (`go doc encoding/json Marshal`, Go 1.27.2).

The rules apply in this order, and the first rule that matches decides. `Decide` fills each check in the checks, also after the rule that decided. The checks are `ceiling`, `fit`, `gain`, `prerequisite`, `floor_time`, `quota` and `capacity`.

| Order | Rule | Condition | Next |
|---|---|---|---|
| 1 | `ceiling_lowered` | w is above the ceiling | the ceiling |
| 2 | `floor_rises` | the p90 floor time is `fail`, and w is above the base | w − 1 |
| 3 | the reason of the fit | the fit is not valid | w |
| 4 | `falls` | X(w) is below X(w−1) on the fit, and w is above 1 | w − 1 |
| 5 | `ceiling` | w equals the ceiling | w |
| 6 | `flat` | the gain is below 0.05 | w |
| 7 | `prerequisite` | w + 1 is 6 or more, and T5b does not enforce or the seat plan does not cover w + 1 | w |
| 8 | `floor_time` | the p90 floor time is not `pass` | w |
| 9 | `quota` | the quota is not `pass` | w |
| 10 | `capacity` | the lock-timeout check is not `pass` | w |
| 11 | `open` | each other case | w + 1 |

An open is a Next above w, and a close is a Next below w. The record has no separate field for them, because `next` and `width` give them (§5.6). `Decide` does not read the stage. Shadow and enforce run the same decision (shadow contract, rule S2).

### 5.5 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| SR1 | The decider is the new leaf package `go/internal/slotramp`: `FitUSL`, `Fit.X` and `Decide`. It imports no package of this module. | A small closure keeps the decision version stable (shadow contract §4.3). T5a CA3 does the same. | The rules in `orchestrator` or in `cmd/evolve`: each change of those packages then resets the evidence count. |
| SR2 | A point is full-width time only (§5.2). | K4, K5: 74.2% of the hours at N = 1 follow a quota hold. | Each live count (O1): the curve then holds the quota. |
| SR3 | One reader of ship rates lives in `lanetime`, keyed by width and live count. T5a slice S2 reads X(N) from it. | `lanetime` is a leaf of the standard library (K15). One home for one reading. | A reader in `slotramp`: it then imports `lanetime` and stops being a leaf. A second reader in T5a: two homes. |
| SR4 | The fit reads the last 10 waves of the wave store. | K3, K10. The PQ readings use windows of 10 waves (K6). | All of the history: it crosses periods, and the fit has no valid answer (K10). |
| SR5 | The fit is Poisson maximum likelihood on a fixed grid, with a closed form for λ (§5.3). | The counts are small (K11). The grid has no start point, so a run gives the same answer each time. AT1b separates it from least squares (§5.3). | Least squares on X ([CRAN `usl`](https://stat.ethz.ch/CRAN/web/packages/usl/vignettes/usl.pdf)): a point of 1 h then weighs as much as a point of 200 h. On AT1b it gives λ 0.3647 against 0.30. A numeric optimizer: its answer depends on its start point. |
| SR6 | A valid fit needs 3 widths or more with 25 ships each, 6 points or more, and β under the top of its grid. The width rule comes first (§5.3). | Plan §5 asks for six points. The USL has three parameters. K10, K11. | Two widths: a curve of three parameters has no check on two widths. A refusal at α = 1: a flat curve then never shows. The probe of S4 then cannot report a plateau. |
| SR7 | A decision opens one slot at most. The ramp decides once at each wave boundary. A close to a lowered ceiling happens at once. | Plan D10. A trial needs a held width (K11). A rollback must not wait (G6). | More slots for each step: one trial then cannot tell which slot helped. |
| SR8 | A slot opens only when the fitted gain is 5% or more. | Judgment. A point with 25 ships has a standard error of 20% (K11). A gain under a quarter of that cannot pay a seat (T5b §6.4). | Any gain above 0: the ramp then opens on noise. |
| SR9 | A width of 6 or more needs T5b at enforce and a seat plan that covers the width. In S1 and S2, both inputs are false. | Plan D10, research R12, K6, K7, K18. | A slot-6 gate on the ceiling alone: the operator can raise the ceiling before the runners exist. |
| SR10 | The p90 floor time passes when the last citable wave at width w has a `cycle_floor_p90_s` at most 10% above a reference. The reference is the median of the citable waves of the window. No citable wave gives `unmeasured`. | The item asks that p90 floor time holds. T0 D24 defines the measure. The 10% is our judgment. | No floor check: a slot then opens while the host saturates (K18). |
| SR11 | The quota check passes when each route chain of `cli_routing` holds a family with a week use under 80%. The chains come from `cliroute.FamilyChains` (`go/internal/cliroute/family_chains.go:10-31`), and the use from `usageprobe.WeekUsed`. A read error, or no reading for each family of a chain, gives `unmeasured`. From S3, the seat check of §6.2 adds a gate for each width of 6 or more. | K6, K7, K8. A lane falls back along its chain, so one family with room on each chain serves each lane. The 80% keeps a reserve for the console and for the spread of burn (0.75% to 1.93%, K8). It is our judgment. | One family under 80% anywhere: a family outside the chain of a lane then passes the check while the lane family is exhausted. No quota check: K6 shows that the quota already costs slot time. |
| SR12 | The lock-timeout check calls `FleetConfig.AdmitWidth` for w + 1 with the measure of `measureWaveCapacity`. | K14 | A second bound on lock timeouts: two homes for one rule. |
| SR13 | The record is the code `LOOP_RAMP_DECISION` of the module `loop`. The registry accepts a code of a module only with the prefix of that module, here `LOOP_` (`codePrefix` and `BelongsTo`, `go/internal/signalcenter/event.go:109-111`, `:237-239`; `registry.go:78-87`). The record has no field `live` and no field `target`, and its code does not start with `LOOP_ORCH_`. | `RegisterCode` then gives the code an owner. No slot reader takes the record as a sample, because `lanetime.ReadStream` takes only the prefix `LOOP_ORCH_` (K15). T5a CA16 has the same rule. | A `LOOP_ORCH_*` code with `live`: `IdleUse` and `SlotUse` then change (T5a M25). A code of the module `loop` without the prefix `LOOP_`: `RegisterCode` records a conflict and gives no owner. `Center.Emit` then writes the record as `SIGNALCENTER_UNREGISTERED_CODE` at `WARN`, with the field `raw_code` (`go/internal/signalcenter/normalize.go:42-51`, `:63-67`). |
| SR14 | S1 adds no policy key. The ceiling is `fleet.count` through `SizedWidth`, and the console runs the verb. S2 adds `fleet.ramp.stage` with `off` and `shadow`. | K19: S1 then changes no protected file. | A stage key in S1: a console build of protected files for a record that no gate reads yet. |
| SR15 | From S5, at enforce, the next pool target is the lower of `fleet.ramp.max` and the `next` of the last applied record. At any other stage, the target is `fleet.count`. | G6. The ramp never writes `.evolve/policy.json`. | The ramp writes `fleet.count`: a machine edit of an operator value. The window ceiling hook: host pressure already writes it (K13). |
| SR16 | Before any slot above 5, a probe at no spend (S4) runs widths 4 and 3 against 5. It needs the approval of the operator (Q-b). | K10: the window holds one width. K11. The probe answers Q2 with data. | A first trial at width 6: it needs the spend that Q2 holds. |
| SR17 | Each input of T5c is local: run dirs, signals, the ledger and the usage readings. No reader of T5c reads a GitHub run. | ADR-0177 | A Linux tier on GitHub CI: GitHub receives only official releases. |
| SR18 | T5c does not change `go/internal/quotastate/`, `go/internal/budgethistory/` or `go/internal/usageprobe/`. It adds no burn reader. | K16, K17. `usageprobe` already reads the quota, `budgethistory` measures each cycle, and T0 `base.burn` with the seat reader of T5b gives the burn per ship. | A burn reader in T5c: a third home beside T0 and T5b. |
| SR19 | The fields of `slotramp.Decision` are unexported, and a test in `slotramp` checks them by `reflect` (AT11). | The compiler then refuses each write from another package. The test reads no file, so `repocontract.go` needs no row (K19). | A guard that walks the module root for each `Decision` literal: it reads the whole tree. It then needs a row in the protected file `repocontract.go` and an operator approval (K19). |

### 5.6 The record

| Code | Home | When | Fields |
|---|---|---|---|
| `LOOP_RAMP_DECISION` (new) | `go/internal/signalcenter/event.go`, beside `CodeLatencyBudgetExceeded` (`:223`); registered beside it in `registry.go:59`, with the module `ModuleLoop` (SR13) | At each run of `evolve wave ramp`. From S2, at each wave boundary at the stage `shadow`. | `width`, `next`, `base`, `ceiling`, `applied`, `rule`, `checks`, `gain`, `fit`, `waves` |

The record has 10 fields. `signalcenter` keeps 12 fields at most in one event (`MaxFields`, `go/internal/signalcenter/event.go:12`). `Center.Emit` normalizes each event (`go/internal/signalcenter/center.go:111`).

`boundFields` sorts the keys and keeps the first 12. `recordTruncated` then removes one more key and adds the field `truncated` (`go/internal/signalcenter/normalize.go:82-117`). So a record with more than 12 fields loses fields, and no error shows. The record therefore has these limits:

- The field `fit` holds the values of `Fit` in one string: `reason;lambda;alpha;beta;peak;points;widths;ships`. The reason `valid` marks a valid fit.
- The record has no field `would_open` and no field `would_close`. A reader gets them from `next` and `width` (§5.4).
- The field `base` stays. From S5 the ceiling is `fleet.ramp.max`, and rule 2 of §5.4 reads the base.

AT14 reads the stored record back and kills a record with more than `MaxFields` fields.

The record has the module `loop`, the kind `loop.wave` (`KindLoopWave`, `go/internal/signalcenter/event.go:145`) and the severity `INFO` (`:21`). It does not use the kind `loop.halt`, because `lanetime.ReadStream` takes that kind as a mark (`go/internal/lanetime/read.go:194`). It is not an alert, so it does not use `WARN`.

The field `applied` is `false` in slices S1 to S3. The field `checks` lists each check as `name=status`. Slice S1 regenerates `docs/architecture/signal-codes.md` with `evolve signals codes generate`.

### 5.7 The verb

`evolve wave ramp [--waves A-B] [--json] [--project-root P]`

- It reads the wave store and the stream as `evolve wave latency --check` does (K15). With no `--waves`, it reads the last 10 waves.
- It prints the points, the fit and the decision. `--json` prints the fields of the record.
- It writes one `LOOP_RAMP_DECISION` record for each run.
- It exits 0 for each answer of the decider. A read error of the wave store or of the stream exits `exitIO` (2). A usage error exits `exitUsage` (10) through `waveUsageError` (`go/cmd/evolve/cli_contract.go:59-63`, `go/cmd/evolve/cmd_wave.go:105-108`). A read error of a check input gives that check `unmeasured`, and the verb exits 0. AT14 pins the three codes.

### 5.8 Policy keys

| Key | Values | Slice | State |
|---|---|---|---|
| `fleet.count` | integer | none | Exists. The base. S1 reads it, through `SizedWidth`, as the ceiling. |
| `fleet.ramp.stage` | `off`, `shadow`; `enforce` from S4 | S2, S4 | New. The default is `off`. It gets a seed row with the closure `internal/slotramp`. |
| `fleet.ramp.max` | integer | S5 | New. The ceiling. The default is `fleet.count`. The operator raises it only with an answer to Q2. |
| `fleet.ramp.seats` | a map from family to seats | S3 | New. The seats of each family that the operator holds. The operator sets it after row Q2.3 of T5b §6.5. |

The thresholds of §5.3 and §5.4 (1.0 h, 25 ships, 6 points, 3 widths, 0.05, 10% and 80%) are constants of `slotramp`. So a change of a threshold changes the decision version and restarts the evidence count (shadow contract §10.2). The plan adds no feature flag and no environment control value (plan D12).

### 5.9 Files

| File | Change | Slice | Protected |
|---|---|---|---|
| `go/internal/slotramp/` (new package) | `FitUSL`, `Fit.X`, `Decide`, the accessors of `Decision`, their tests, the import guard and the field guard | S1 | no |
| `go/internal/lanetime/shiprates.go` (new) | `ShipRates` and `Rate` | S1 | no |
| `go/internal/signalcenter/event.go`, `registry.go` | The code `LOOP_RAMP_DECISION` and its registration | S1 | no |
| `go/cmd/evolve/cmd_wave_ramp.go` (new), `go/cmd/evolve/cmd_wave.go` | The verb, and its row in the verb table (`cmd_wave.go:91`) and in the usage text | S1 | no |
| `go/.apicover-enforce` | One line for `./internal/slotramp` | S1 | no |
| `docs/architecture/packages/internal-slotramp.md` (new), `internal-lanetime.md`, `internal-signalcenter.md`, `cmd-evolve.md` | The package note and the changed notes | S1 | no |
| `docs/architecture/signal-codes.md` | Regenerated | S1 | no |
| `go/internal/repocontract/repocontract.go` | No change: no test of S1 reads the whole tree (SR19) | none | yes (K19) |
| `go/internal/policy/fleet_ramp.go` (new), `go/internal/policy/fleet.go` | The block `fleet.ramp` | S2, S3, S5 | no |
| `go/internal/policy/stage_keys.go`, `go/internal/gateregistry/` | The reader of the key, the seed row and the ratchet entry | S2 | yes (K19) |
| `go/internal/stageevidence/score.go` | The scorer of the key | S2 | yes (K19) |
| `go/cmd/evolve/cmd_wave_next.go` | The record at each wave boundary | S2 | no |
| `go/cmd/evolve/cmd_wave_ramp.go` | The seat check, through the seat reader of T5b (R-T5b.2) | S3 | no |
| `go/internal/fleet/pool.go` | The held width in the pool signals (AT26) | S4 | no |
| The pool start in `go/cmd/evolve/cmd_loop_orchestrator.go` | The target of SR15 | S4, S5 | no |

## 6. The spend inputs of the ramp

T5b §6 is the one home of the spend figure that the operator confirms under Q2. It holds each price with its date and the cost of the Linux host for each ship and each month. It also holds the seats of each LLM family (T5b §6.2 to §6.5). This spec holds no price and no seat count (K17). A cost or a seat count that T5c needs is a link to T5b §6.

### 6.1 What the ramp gives to the figure

- **X at the next width.** T5b §6.1 takes X from the plan projection. From S1, each valid record holds λ, α and β, and `Fit.X(w + 1)` gives X at the next width. T5b uses it in place of the projection when a valid record exists (R-T5b.2).
- **The step to confirm.** The first enforce opens slot 6 only (SR7). So the operator confirms the rows of T5b §6.5 for slot 6: row Q2.1 (the Linux host) and row Q2.3 (the `claude` seats). The rows for a width above 6 come back with the next fit.

### 6.2 What the ramp reads from the figure

| Input of `Decide` | Source | Slice |
|---|---|---|
| `Runners` | the stage key `runners.linux.stage` of T5b is `enforce` (T5b slice S4, R-T5b.1) | S1 and S2 read false |
| `SeatPlan` | the seats of each family in `fleet.ramp.seats` are at least the seats that the T5b reader gives for X = `Fit.X(w + 1)` (R-T5b.2). With no valid fit, it is false. | From S3. S1 and S2 read false. |

### 6.3 The own inputs of the ramp

Each input has a kind: measured, cited or judgment.

| Input | Value | Kind | Source |
|---|---|---|---|
| `claude` burn per ship | 0.75% to 1.93% of one weekly window | measured, an upper bound | K8 |
| Quota reserve | 80% of a week window | judgment | SR11 |
| Floor of ships at each width | 25 | judgment, from a standard error of 20% | K11, SR6 |
| Least gain for an open | 5% | judgment | SR8 |
| Floor-time margin | 10% | judgment | SR10 |
| X at full width 5 | 0.857 ships per hour | measured | K10 |
| Host cores and peak load | 14 cores, a load of 37.73 | measured | K18 |
| Standard error of a log rate | 1/√k | cited | K11 |

**A finding for the operator.** The quota already costs slot time at 5 slots: wave 192 lost 38.05 slot-hours to `bench` (K6). A seat of the benched family can win back part of that time with no new slot. T5b §6.4 sizes the seats. Synthesis.

## 7. Shadow measurement and the enforce bar

**What shadow records.** From slice S1, each run of `evolve wave ramp` writes one record with `applied=false`. From slice S2, the boundary writes one record at each wave boundary, and each record joins the evidence chain of the key. Only the records from S2 count toward the bar.

| Measure | Definition |
|---|---|
| Coverage | The wave boundaries with one chained record of the current decision version, over the wave boundaries |
| Fit | The reason, the points, the widths and the ships in the field `fit` of each record |
| Wire faults | A record with `rule=open` and a check that is not `pass`, or a record with another rule and each check at `pass` |
| Trial outcome (S4, S5) | After an open, the next fit that includes 25 ships at the new width: kept, or closed with `falls` or `floor_rises` |

`Decide` is pure, so a wire fault marks a fault of the inputs, not of the rule. The scorer of S2 counts wire faults as escapes and as false stops.

**The enforce bar of the probe (S4, widths of 5 or fewer, no spend).**

1. The operator approves the probe (Q-b).
2. T5a enforces, so the pool holds its width (R-T5a.2).
3. T0 slice S3 gives a citable `cycle_floor_p90_s` for two waves (R-T0.1).
4. The pool signals carry the held width (AT26).
5. Two waves of chained records have coverage 1.0 and 0 wire faults.

**The enforce bar of a slot above 5.**

1. The operator confirms rows Q2.1 and Q2.3 of T5b §6.5, and raises `fleet.ramp.max` by one.
2. T5b enforces on its own bar (R-T5b.1).
3. `fleet.ramp.seats` covers the seats that the T5b reader gives for `Fit.X(w + 1)` (R-T5b.2).
4. The fit is valid in the window: 3 widths or more with 25 ships each, and 6 points or more.
5. The fit gives a gain of 5% or more at the next width.
6. Two waves of chained records have coverage 1.0 and 0 wire faults.
7. `evolve stage verify fleet.ramp.stage` returns `ready` on an intact chain (shadow contract §6.1).

**The flip.** It follows §6.1 of the shadow contract, at a wave boundary. After the flip, each opened slot is a trial. The decision at the next boundary keeps or closes it, from the fit that holds the new point.

## 8. Rollback

1. Set `fleet.ramp.max` to a lower value in `.evolve/policy.json`. The next pool starts at the lower width (SR15).
2. The lanes above the new width finish. No lane stops, and the pool admits no lane above the new width.
3. To stop the ramp, set `fleet.ramp.stage` to `shadow`. The next pool then starts at `fleet.count`.
4. To stop the records too, set `fleet.ramp.stage` to `off`.

Slice S1 has no value to roll back. A revert of its landing unit lands through the local landing of ADR-0177 (decisions 4 and 7).

**Triggers.** Roll back when one of these shows in an enforce wave:

- a live count above `fleet.ramp.max`;
- two trials in a row that close with `falls` or `floor_rises`;
- a family that runs out of its window while no seat of the plan covers it;
- a 15-minute host load above the load of the last wave at width 5.

## 9. Red-first acceptance tests

The inbox item `throughput-t5c-slot-ramp` is the console queue file `console-queue/10x-items/throughput-t5c-slot-ramp.json`, not a file of the repository. Its acceptance rows, quoted in short:

| Row | Quote |
|---|---|
| A1 | "It opens no slot above 5 until the operator answers Q2 again with the burn per ship of T0, the X(N) curve of T5a and the Linux-portable share." |
| A2 | "The red test of the plan (section 6.1) proves that a new slot opens only when the fitted curve of X(N) still rises." |
| A3 | "A test proves that the ramp opens no slot when the fitted curve is flat or falls, or when p90 floor time rises." |
| A4 | "A test proves that the ramp adds one slot at a time (D10)." |
| A5 | "A wave reading gives the LLM burn per ship of each model family." |
| A6 | "Before enforce, a reading gives X(N) at N = 1 to 8 with at least six points (section 5)." |
| A7 | "A test proves that a lower slot count in .evolve/policy.json closes the extra slots (the rollback). Changed functions at 100% coverage." |

The plan gives the red test of T5c in its section 6.1: "A new slot opens only when the fitted curve of X(N) still rises." That test is AT4.

Each test below is red before its slice. The kind column has three values:

- `behavior`: the test is red because of a change of behavior;
- `pin`: the test passes today and guards a behavior that exists;
- `guard`: the test checks a structure.

| Id | Test (behavior) | Package | Kind | Red today because | Rows | Slice |
|---|---|---|---|---|---|---|
| AT1 | The fixture AT1 of §5.3 comes from a known curve. `FitUSL` gives a valid fit with 6 points, and α within 0.01 and β within 0.001 of the curve. | `slotramp` | behavior | No fit exists. | A2 | S1 |
| AT1b | The fixture AT1b of §5.3: the points of AT1 at widths 2 to 6, plus width 6 with 1.0 h and 4 ships. `FitUSL` gives λ within 0.01 of 0.30, and α of 0.03 or more. | `slotramp` | behavior | No fit exists. | A2 | S1 |
| AT2 | The points of K10: rule 1 drops width 8, and the fit gives `few_widths`. The fixture "Bound" of §5.3 gives `fit_at_bound`. | `slotramp` | behavior | No fit exists. | A6 | S1 |
| AT3 | The fixture AT3 of §5.3 gives `few_points`. Six points at two widths give `few_widths`. Each of the two is a `Fit` with `Valid` false, the reason in `Reason`, and `Lambda`, `Alpha`, `Beta` and `Peak` 0. `Decide` gives the gain 0 on each of the two, and on the fit of AT1 at width 0. The fit of the fixture "Flat" at width 0 also gives the gain 0. | `slotramp` | behavior | No fit exists. | A6 | S1 |
| AT4 | A valid fit with a gain of 5% or more, width 4, ceiling 5, each check `pass`: Next is 5 and the rule is `open`. | `slotramp` | behavior | No decider exists. | A2 | S1 |
| AT5 | A fit with a gain under 5% gives `flat` and Next w. A fit with X(w) below X(w−1) gives `falls` and Next w − 1. | `slotramp` | behavior | No decider exists. | A3 | S1 |
| AT5b | The fixture "Flat" of §5.3 gives a valid fit with α 1, β 0 and `Peak` 0. `Decide` at width 4, base 4, ceiling 5 and each check `pass` gives a gain of 0, the rule `flat` and Next 4. | `slotramp` | behavior | No fit exists. | A3 | S1 |
| AT6 | Base 4 and ceiling 5, a valid fit with a gain of 5% or more, and each other check `pass`. At width 4, the floor at `fail` or at `unmeasured` gives `floor_time` and Next 4. At width 5, the floor at `fail` gives `floor_rises` and Next 4. | `slotramp` | behavior | No decider exists. | A3 | S1 |
| AT7 | The inputs are width 5, ceiling 8, a gain of 5% or more and each check `pass`. With `Runners` or `SeatPlan` false, the rule is `prerequisite` and Next is 5. With both true, Next is 6. | `slotramp` | behavior | No decider exists. | A1 | S1 |
| AT8 | Over a table of inputs, Next is never above w + 1 and never above the ceiling. Next is below w − 1 only with `ceiling_lowered`. | `slotramp` | behavior | No decider exists. | A4 | S1 |
| AT9 | Width 7 and ceiling 5 give `ceiling_lowered` and Next 5. | `slotramp` | behavior | No decider exists. | A7 | S1 |
| AT10 | `slotramp` imports no package of this module. The test parses the files of its own directory only, as the `lanetime` test does (K15). | `slotramp` | guard | The package does not exist. | A2 | S1 |
| AT11 | Each field of `slotramp.Decision` is unexported. The test reads the type by `reflect` and reads no file. | `slotramp` | guard | The package does not exist. | A2 | S1 |
| AT12 | A fixture wave: `ShipRates` gives the hours of each width and live count. A ship counts at the live count before its end. A ship span with the verdict FAIL, a sample of another PID and a sample outside the wave window do not count. A wave with no `ended_at` ends at its last sample. | `lanetime` | behavior | No reader exists. | A6 | S1 |
| AT13 | The import test of `lanetime` passes with the new file. | `lanetime` | pin | The test exists (K15). | A6 | S1 |
| AT14 | A fixture plane holds 10 waves at width 5 and `fleet.count` 5. `evolve wave ramp --json` gives `few_widths`, Next 5, exit 0 and one `LOOP_RAMP_DECISION` with `applied=false`, the kind `loop.wave` and the severity `INFO`. The test reads the stored `LOOP_RAMP_DECISION` back from the stream, and `signalcenter.IsRegistered` gives the module `loop` for its code. The record holds `rule=few_widths`, `width=5`, `next=5` and `gain` 0, and it has no field `truncated` and no field `raw_code`. The field `fit` has the reason `few_widths`, and its λ, α, β and peak are 0. A bad flag exits 10, and a broken wave store exits 2. | `cmd/evolve` | behavior | No verb exists. | A1, A6 | S1 |
| AT15 | The stream of AT14 with and without the record: `lanetime.ReadStream` gives the same samples and the same marks. The record has no field `live` and no field `target`. | `cmd/evolve` | behavior | No record exists. | A1 | S1 |
| AT16 | A fixture plane with `fleet.count` 4 and waves at width 5 gives `ceiling_lowered` and Next 4. | `cmd/evolve` | behavior | No verb exists. | A7 | S1 |
| AT17 | The clock is the `env.now` of the fixture. Each family of one route chain is at 80% or more, and a family outside the chains is under 80%. The quota check is then `fail`. A broken usage file and a missing usage file each give `unmeasured`. A wave with no measured cycle gives the capacity check `unmeasured`. | `cmd/evolve` | behavior | No verb exists. | A1 | S1 |
| AT18 | Two runs on the same fixture give the same record fields. | `cmd/evolve` | behavior | No verb exists. | A2 | S1 |
| AT19 | The policy accepts `fleet.ramp.stage` `off` and `shadow`, refuses `enforce` with a message that names slice S4, and refuses `maybe`. With no key, the stage is `off`. | `policy` | behavior | The strict decode refuses the key. | A7 | S2 |
| AT20 | At the stage `shadow`, `evolve wave next` writes one chained record. At `off`, it writes none. | `cmd/evolve` | behavior | No boundary step exists. | A1 | S2 |
| AT21 | Width 5, ceiling 6, a valid fit with a gain of 5% or more, `Runners` true and each check `pass`. A stub seat reader of T5b gives 3 `claude` seats, and `fleet.ramp.seats` holds 2. Then `SeatPlan` is false and the rule is `prerequisite`. With 3 seats, `SeatPlan` is true. The stub gets X = `Fit.X(w + 1)`. | `cmd/evolve` | behavior | No seat check exists. | A1 | S3 |
| AT22 | With a fit that is not valid, `SeatPlan` is false and the verb does not call the seat reader. | `cmd/evolve` | behavior | No seat check exists. | A1 | S3 |
| AT23 | At enforce, the probe holds width w − 1 until that width has 25 full-width ships, and it never raises the width above `fleet.count`. | `cmd/evolve` | behavior | No probe exists. | A6 | S4 |
| AT24 | At enforce, an applied open raises the next pool target by one, and no second open comes at the same boundary. | `cmd/evolve` | behavior | No enforce path exists. | A4 | S5 |
| AT25 | A lower `fleet.ramp.max` gives a lower target at the next pool start. The lanes above it finish, and no lane stops. | `cmd/evolve` | behavior | No enforce path exists. | A7 | S5 |
| AT26 | A window narrows a pool with a target of 5 to 4 slots. The pool signals carry the held width 4, and `ShipRates` gives points at width 4. | `fleet`, `lanetime` | behavior | The signals carry only `target`. | A6 | S4 |

Each test must kill its mutation:

| Mutation | Test |
|---|---|
| Least squares in place of the Poisson likelihood | AT1b |
| No drop of a width under 25 ships | AT2 |
| The rule `few_points` before the rule `few_widths` | AT2 |
| A fit valid at two widths | AT3 |
| A walk of the grid after rule 2 or rule 3 matches | AT3 |
| A gain of X(w+1) / X(w) − 1 with no case for a fit that is not valid or for X(w) = 0 | AT3, AT14 |
| `Fit.X` with no case for a width below 1 | AT3 |
| A peak with no case for β = 0 | AT5b |
| A record with more than `MaxFields` fields | AT14 |
| A code without the prefix `LOOP_` of the module `loop` | AT14 |
| A fit refused at α = 1 | AT5b |
| An open with a flat fit | AT5, AT5b |
| An open at an `unmeasured` floor | AT6 |
| No slot-6 rule | AT7 |
| Next = w + 2 | AT8 |
| No close at a lowered ceiling | AT9, AT16 |
| An exported field of `Decision` | AT11 |
| The record carries `live` and `target` | AT15 |
| One family under 80% anywhere passes the quota check | AT17 |
| A tie broken by the order of the map | AT18 |

Each changed function is at 100% coverage under the step `cover-changed`. That is row A7. Row A5 is the T0 reading of `base.burn` (R-T0.2) and the seat reader of T5b (R-T5b.2). T5c adds no burn reader (SR18).

## 10. Build slices

| Slice | Content | Tests | Needs | Stage effect | Route |
|---|---|---|---|---|---|
| **S1** | The fit, the decider, the reader of ship rates, the verb and the record | AT1 to AT18, AT1b, AT5b | an operator go (§10.1) | None. The console runs the verb. | console build, through the local console landing; no protected file (K19) |
| S2 | The key `fleet.ramp.stage` at `off` and `shadow`, the seed row, the scorer and the record at each wave boundary | AT19, AT20 | S1 | Records count toward the bar. | console build (`stage_keys`, `gateregistry`, `stageevidence`) with an operator approval of each protected diff |
| S3 | The seat check: the seat reader of T5b for `Fit.X(w + 1)` and the key `fleet.ramp.seats` | AT21, AT22 | S1; T5b slice S3 (R-T5b.2) | The seat check gates slot 6. | lane when lanes land locally (R-LF.1), else console build |
| S4 | The probe at widths 4 and 3 against 5, at no spend, and the held width in the pool signals | AT23, AT26 | S2; T5a at enforce; T0 slice S3; the answer to Q-b | The fit gets three widths. | console build |
| S5 | The ramp above 5: `fleet.ramp.max`, the value `enforce` and the pool target of SR15 | AT24, AT25 | S3, S4; T5b at enforce; the answer to Q2 | Slots open one at a time. | console build |

### 10.1 The first slice (S1)

S1 records the fit and the decision of the ramp on the recorded history. It changes no width, no admission, no policy value and no reading of today. It needs no spend and no live wave.

- **Approval.** Operator decision Q2 of 2026-12-01 opens the design only (§1). S1 is a build with no spend. It starts on an operator go, which the console asks for with this spec.
- **Route.** A console build. It lands through the local console landing (ADR-0177 decisions 4, 7 and 18). A lane cannot build it today. The runtime has `integration.main_source` `local` (`runtime/.evolve/policy.json:211`), and `evolve wave next` refuses to start at `local` until lanes support it (ADR-0177 decision 19). S1 reads no GitHub run (SR17).
- **Files** (§5.9 has the rows):
  - the new package `go/internal/slotramp`, with `FitUSL`, `Fit.X`, `Decide`, the accessors of `Decision`, the import guard and the field guard;
  - `go/internal/lanetime/shiprates.go`, with `ShipRates` and `Rate`;
  - the code `LOOP_RAMP_DECISION` in `go/internal/signalcenter/event.go` and `registry.go`;
  - `go/cmd/evolve/cmd_wave_ramp.go` and its row in `go/cmd/evolve/cmd_wave.go`;
  - one line in `go/.apicover-enforce`;
  - the package notes and the regenerated `docs/architecture/signal-codes.md`.
- **The inputs of the verb:**

| Input | Source | Mapping to `Input` |
|---|---|---|
| Width w | `laneTargetWidth` of the newest wave (`go/cmd/evolve/cmd_wave_capacity.go:122-133`): the highest `target` of the lane launches of its PID | `Width` |
| Base and ceiling | `FleetConfig().SizedWidth()` (`go/internal/policy/fleet.go:164-170`): the lower of `fleet.count` and `fleet.concurrency` | `Base`, `Ceiling` |
| Samples | `lanetime.WaveSamples` with the PID of each wave record (`go/internal/lanetime/slots.go:59-64`), as the latency check does | a wave with no `ended_at` ends at its last sample (`:66-71`) |
| Capacity | `AdmitWidth(w + 1, measure)` with the measure of `measureWaveCapacity` (`go/internal/policy/fleet_capacity.go:63-76`, `go/cmd/evolve/cmd_wave_capacity.go:99-120`) | `nil` → `pass`; a `CapacityError` with `measured_cycles` → `unmeasured` (`fleet_capacity.go:64-66`); with `lock_timeouts_per_cycle` → `fail` (`:75`); a read error → `unmeasured` |
| Quota | `usageprobe.WeekUsed(evolveDir, env.now())` and `cliroute.FamilyChains` (SR11) | each chain holds a family under 80% → `pass`; a read error or no reading → `unmeasured`; else `fail`. A missing usage file gives an empty map with no error (`go/internal/usageprobe/windows.go:51-52`), so the verb maps an empty map to `unmeasured`. |
| Clock | `env.now` of the wave verbs (`go/cmd/evolve/cmd_wave.go:55`) | `WeekUsed` drops a window after its reset (`go/internal/usageprobe/week_used.go:35-37`), so a test injects the clock |
| Floor | `unmeasured`, until T0 slice S3 lands (R-T0.1) | `Floor` |
| T5b and seats | false, because neither T5b at enforce nor the seat check exists (§6.2) | `Runners`, `SeatPlan` |

- **Red tests first:** AT4, AT7 and AT2. Today no fit and no decider exist.
- **Other tests:** AT1, AT1b, AT3, AT5, AT5b, AT6, AT8 to AT18.
- **The expected record on today's history.** The last 10 waves are 186 to 195, and each point has width 5 (K1, K2). So rule 2 `few_widths` decides whatever the count of points, with Next 5, `gain` 0, and λ, α, β and the peak 0 (§5.3, §5.4). If the points of width 5 hold fewer than 25 ships, rule 1 drops them, and `few_widths` decides too. Wave 195 has no `ended_at`, so it ends at its last sample (§5.2). Slot 6 stays closed by three rules: the ceiling, the prerequisites and the fit.
- **Protected surface:** none (K19). No test of S1 reads the whole tree (SR19), so `go/internal/repocontract/repocontract.go` needs no row. The build adds a package to `go/.apicover-enforce`, which T5a slice S1 also does. The baseline-growth review must keep that line.
- **What S1 does not do:** it adds no policy key, writes no `.evolve/policy.json`, starts no loop and calls no LLM CLI. It reads no GitHub run.

## 11. Requirements on the sibling components

| Id | Component | Requirement | State |
|---|---|---|---|
| R-T5a.1 | T5a | Slice S2 of T5a reads X(N) from `lanetime.ShipRates`, as the sum of the rows of one live count. It writes no second reader. | Open. T5a S2 is not built. |
| R-T5a.2 | T5a | The pool holds its width between exits, so full-width time is most of the wave. This is T5a at enforce. | Open. T5a enforces after T2b. |
| R-T0.1 | T0 | `floor.cycle_floor_p90_s` with `citable` for each wave (T0 D24, slice S3). | Planned in the T0 spec |
| R-T0.2 | T0 | `base.burn` for each family (T0 slice S5). The seat reader of T5b reads it (T5b R-T0.1). | Planned in the T0 spec |
| R-T0.3 | T0 | The cause of `usage_status=unavailable` for `agy`, so its burn becomes citable (T0 open item). | Open |
| R-T5b.1 | T5b | The stage key `runners.linux.stage` of T5b (T5b slice S4). `Runners` is true only at `enforce`. The Linux host runs outside GitHub (ADR-0177), and its verdicts land in the local hub. | Open. The T5b spec is proposed, revision 1. |
| R-T5b.2 | T5b | The seats of each family at a given X come from one function that `evolve wave spend` (T5b LR20) and `evolve wave ramp` both call. T5b takes X from `Fit.X(w + 1)` of the last valid record when one exists. | Open. T5b slice S3. |
| R-T5b.3 | T5b | T5b §6 names the CPU architecture of each Linux host, for example arm64 for the `c8g`. A test that fails only on Linux shows at the release PR (ADR-0177 decision 10). It also names the 5-hour window of a Max seat. Both points come from the round-1 review of T5c. | Open |
| R-T5c.1 of T5b | T5c | T5b asks T5c to set `fleetbudget.Config.CapacityCycles` from the seats per window of T5b §6.4 (T5b LR22). T5c rejects the write: the ramp writes no policy value (SR15). The value is the operator key `fleet.budget.capacity_cycles` (`go/internal/policy/fleet.go:134-139`, read at `go/internal/loopwave/size.go:33`). The operator sets it when the seats of row Q2.3 change. T5c accepts the second part: it opens slot 6 only after Q2 (SR9, G3). | Answered here |
| R-P.1 | Plan | Plan §6.2 asks for "X(N) at N = 1 to 8 with at least six points". This spec reads it as six full-width points over three widths or more. Points above 5 come only from trials after Q2. | Open. The plan names this at its next revision. |
| R-P.2 | Plan | Plan §10 Q2 records operator decision Q2 of 2026-12-01. The design of T5b and T5c goes ahead. The spend waits for a confirmed figure from T5b §6. Today the plan holds only the status of 2026-11-30. | Open. The plan names this at its next revision. |
| R-LF.1 | Local-first plan, slice S3 | Lanes land locally, so a live wave runs and S2 can record at a boundary. | Planned in the local-first plan |

## 12. Limits

- A shadow wave cannot run a trial. On today's window, the fit gives `few_widths` at each run until the probe of S4 runs.
- One trial of 25 ships detects only a large change. A gain of 10% needs about 596 ships at each width (K11).
- The burn values of K8 count each use of the account, also the use of the console. They are upper bounds.
- The reader of S1 drops no gap between two samples. K4 left out 89.54 h of gaps above 6 h. So the verb does not give the hours of K4 and K10 exactly. The window of one wave and its PID bound the effect.
- Until S4, the width is the field `target`, not the held width. A narrowed window or a `fleet.concurrency` below `fleet.count` then removes full-width time, and each fit gives `few_points` or `few_widths`. The hold is safe. S4 records the held width (AT26).
- Full-width time leaves out the short refill gap after each exit. So X at full width is a little above the X of the wave. The bias is the same at each width. Synthesis.
- S1 does not remove the hours of a main-red stop. A stop lowers X at the width of its period. The window of 10 waves and the trials bound the effect.
- The fit assumes the shape of the USL. If the ship window caps X (about 5.1 ships per hour, F2.2), X stays flat at each width. The fit then gives α near 1 and no gain, and the ramp holds with `flat` (AT5b). That is the correct answer.
- T5c holds no price. T5b §6 gives the date of each price.

## 13. Open questions

**Q-a. The tier and the seats of the current `claude` account.**

- *Why it is open:* the seat figure of T5b §6.4 scales with the price of one seat. The usage reading does not name its account (T5b Q-b).
- *Recommendation:* the operator answers it at T5b Q-b. T5c reads only the result, `fleet.ramp.seats`.

**Q-b. The probe at no spend (slice S4).**

- *Question:* does the operator approve a probe of widths 4 and 3 against 5?
- *Cost:* a floor of 25 ships takes about 36 h at width 4 and 49 h at width 3, if X falls with the width. The loss is then at most 22.9 ships in about 85 h. If X is flat, the loss is 0. Synthesis from K10.
- *Value:* the probe gives the slope at width 5. A flat curve shows that slot 6 buys no ships, before any spend. The fit can show it, because α = 1 is valid (SR6, AT5b).
- *Recommendation:* approve the probe after T5a enforces, and before the spend of Q2.

**Q-c. The Linux host.**

- *Owner:* T5b decides the host, its vendor and its region (T5b Q-a, row Q2.5).
- *Recommendation:* T5c reads only the stage of T5b (R-T5b.1).

**Q-d. The terms of each plan.**

- *Question:* do the terms of each subscription allow more seats for automated lanes?
- *Recommendation:* the operator confirms the terms before row Q2.3 of T5b §6.5 buys a seat.

## 14. Revision 2: the round-1 findings

The round-1 review gave a FAIL with 3 HIGH, 8 MEDIUM and 3 LOW findings. Revision 2 fixes each HIGH with a red-first test or a recomputed number. It rejects no finding. Two findings move to T5b, the home of the spend figure.

| Finding | Severity | Change |
|---|---|---|
| A whole-tree guard (AT11) needs a row in the protected `repocontract.go` | HIGH | AT11 is now a `reflect` test of unexported fields, and it reads no file (SR19, K19, §5.9, §10.1). The S1 route is a console build through the local console landing. |
| AT2 and the worked example break the rule order | HIGH | The order is now drop, `few_widths`, `few_points` (§5.3). AT2, AT3 and the worked examples follow it. Rule 1 counts the ships of the points of one width. A new mutation row kills the other order. |
| The least-squares mutation survives AT1 and AT2 | HIGH | AT1b separates the two fits: λ 0.3031 against 0.3647 (§5.3, a grid run of 2026-12-01). |
| Exit codes differ from the CLI contract | MEDIUM | §5.7 uses `exitIO` (2) and `exitUsage` (10). AT14 pins them. |
| Inputs of the verb are not specified | MEDIUM | §10.1 has an input table. §5.6 names the kind and the severity. AT12, AT14 and AT17 test the mapping. |
| α = 1 makes a flat curve invalid | MEDIUM | Rule 4 refuses only β at the top of its grid. AT5b tests the fixture "Flat". |
| `target` is not the held width | MEDIUM | Terms, §12 and slice S4 with AT26. |
| The sources of the spend figure | MEDIUM | Moved to T5b §6, the one home (K17, §6). T5c tags each of its own inputs as measured, cited or judgment (§6.3). R-T5b.3 carries the points on the architecture and on the 5-hour window. |
| The confirm table has no total of seats | MEDIUM | Moved to T5b §6.5. §6.1 names the rows Q2.1 and Q2.3 for slot 6. |
| No repo record of decision Q2 of 2026-12-01 | MEDIUM | §1 cites the console record. R-P.2 asks the plan to record it. §10.1 says that S1 waits for an operator go. |
| One family under 80% anywhere passes the quota check | MEDIUM | SR11 checks each route chain. AT17 kills the old rule. |
| The S1 route says "lane or console build" | LOW | §10 and §10.1: a console build through the local console landing (ADR-0177 decisions 4, 7, 18 and 19). |
| The inbox item is not found | LOW | The header and §9 give the queue file. |
| Gap rule, today's points and AT6 | LOW | §5.2 and §12 state the gap difference and the end of an open wave. With the new rule order, today's record does not depend on the count of points, so §10.1 does not need it. AT6 sets the ceiling above the base. |

The times of K7 and K8 are now UTC. The reading of 95% is at 2026-11-22T12:19Z, as the file writes it.
