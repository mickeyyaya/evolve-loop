# Plan: a wider wave, a faster build and gates that test once

- **Status:** partly built, 2026-11-21 (5 of 7 components done; W3 is superseded by W4; W5 is built at stage `shadow`). Earlier status: accepted, 2026-10-19. The operator chose the three decisions of §4 on 2026-10-19.
- **Research:** [wave-latency-2026-10](../research/wave-latency-2026-10.md). **Decision:** [ADR-0143](../architecture/adr/0143-admission-holds-only-shared-edits-and-the-ship-gate-owns-api-drift.md).
- **Related:** [ADR-0139](../architecture/adr/0139-a-wave-orchestrator-supplies-admits-and-backfills-every-lane.md) (the wave orchestrator), [ADR-0105](../architecture/adr/0105-identity-preserving-fleet-rebase.md) (the identity rebase), [ADR-0136](../architecture/adr/0136-each-model-tier-walks-separate-quota-pools-and-agy-runs-argon-medium-at-deep-and-top.md) (quota pools per tier).

## Table of contents

- [1. The problem](#1-the-problem)
- [2. The levers](#2-the-levers)
- [3. Candidate designs for each lever](#3-candidate-designs-for-each-lever)
- [4. Decisions](#4-decisions)
- [5. Components and order](#5-components-and-order)
- [6. Verification](#6-verification)
- [7. Limits](#7-limits)

## 1. The problem

Waves 130 to 133 shipped 18 cycles in 12.8 hours: 12.0 hours of waves and 46 minutes of boundaries. That is about 1.4 ships per hour. The research finds three causes, in order of size:

1. Half of the slots were idle (F2.1). The pool backlog cause is fixed (F2.2). The admission reach is the cause that remains (F2.3 to F2.5).
2. Build is 46% of lane time. An agy build takes about 2.4 times the model time of a claude build (F3.1, F3.3).
3. The gates are 28% of lane time, and the ship tests again what the floor tested (F3.2, F4.2).

## 2. The levers

| Lever | Expected gain | Evidence |
|---|---|---|
| A. Admission | up to 2 more live lanes while a lane edits `internal/core` | F2.3, F2.4, F2.5 |
| B. Build family | about 14 minutes less model time for each build that moves from agy to claude, while quota allows it | F3.3, F3.5 |
| C. One verdict store | the ship skips a package that the floor tested green on the same content key. That saves about 3 minutes for each ship and some CPU load. | F4.1, F4.2, F4.3 |

## 3. Candidate designs for each lever

Each criterion scores 1 (poor) to 5 (good). The criteria are the gain, the risk and the change size.

### Lever A: admission

| Design | Gain | Risk | Change | Total |
|---|---|---|---|---|
| A1. Keep the reach rule | 1 | 5 | 5 | 11 |
| A2. Reach of direct imports only | 1 | 4 | 4 | 9 |
| A3. Optimistic admission: hold only shared edits and the hub; the ship gate owns API drift | 5 | 3 | 4 | **12** |
| A4. Reach of exported-API changes only | 4 | 4 | 1 | 9 |
| A5. Overlap of reverse dependencies | 1 | 5 | 3 | 9 |

A3 wins. A2 frees almost nothing for a core lane, because core imports 86 packages directly (F2.4). A4 needs a signal that exists only after the build. A3 costs a rebase and a gate run when two lanes really collide, and the ship already pays that cost (F2.5).

Current practice agrees (research O1 to O5, ADR-0143).

### Lever B: build family

| Design | Gain | Risk | Change | Total |
|---|---|---|---|---|
| B1. Keep agy first | 1 | 5 | 5 | 11 |
| B2. Claude first always | 5 | 2 | 5 | 12 |
| B3. Headroom-aware order: claude first while the Claude week window has headroom, agy first after | 4 | 4 | 3 | **11, chosen** |

B2 scores highest on this table, but it spends the Claude week window with no limit. The week window ran out on 2026-10-18 in the burn window. The operator chose B3: it takes the gain while the window is low and gives it back before the window runs out. B3 is the standard router shape: filter on quota, then order by measured speed (O8). The speed to measure is the lane time to a PASS for each family. The time of one call does not predict the result (O9).

### Lever C: verdict store

| Design | Gain | Risk | Change | Total |
|---|---|---|---|---|
| C1. Each gate runs its own tests | 1 | 5 | 5 | 11 |
| C2. The floor writes the store; the ship reads it at stage shadow, then enforce | 4 | 4 | 3 | **11, chosen** |
| C3. One gate run per tree SHA, shared by all phases | 5 | 2 | 1 | 8 |

C2 ties C1 on the total. It is the only design with both a gain and a risk score of 4 or more. It reuses the store and the content key that the ship shadow already proved (0 escapes in 1826 results, F4.3). C3 changes the phase order of the gates. The Go test cache is not an option, because our tests read files outside the module (O6).

## 4. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Admission holds a candidate only when it edits a package that a running lane edits, or when both are hubs. It drops the reach check. The ship-window lease usually serializes the ships of overlapping lanes. | F2.3 to F2.5, O1 to O5 | A1, A2, A4, A5: see §3. |
| D2 | D1 starts at stage `shadow`. The admission shadow records each candidate that the reach rule holds and D1 admits, and the ship records each rebase conflict between two such lanes. W1 builds the admission record only. At `shadow` such lanes never run together, so the ship record (W1b) counts only at `enforce`. | the stage pattern of ADR-0139 | Enforce at once: the conflict rate is unknown. |
| D3 | After one wave of shadow, D1 moves to `enforce` if fewer than one in five new admissions fail the ship gate. The shadow gives the count of new admissions only. The failure rate comes from the ship record of W1b in the first `enforce` wave. Above one in five, the stage goes back to `shadow`. | F2.5 | A fixed date: the data decides. |
| D4 | The build seat moves a family whose week window is at or above `headroom_pct` (default 60%) to the tail of the chain. It orders the rest by the measured lane time to a PASS of each family over the last 20 builds, from W0. With no measure yet, the order is claude, agy, agy-claude. A quota exit puts the family in the present cooldown. | F3.3, F3.5, O8, O9 | B1, B2: see §3. An order by call latency: O9. |
| D5 | Until D4 lands, the policy sets the builder to claude first at the next boundary, because the week window is 14% used. | F3.5 | Wait for D4: the gain starts now. |
| D6 | The build floor writes its package verdicts to the store of `internal/testverdict` with the content key of the ship. The audit does not write the store, because its test runs are tagged `acs` or `integration`, and a tagged run is never cacheable. The key also holds the toolchain, the test flags and the gate id, and the store refuses a record with no gate id. The ship skips a package with a green verdict on the same key, and it never reuses a FAIL. At `shadow` the ship looks up, still runs, and records each mismatch. After one wave with 0 mismatches it moves to `enforce`, and a new verb, `evolve verdicts wipe`, empties the store. | F4.2, F4.3, O6, O7 | C1, C3: see §3. The Go test cache: O6. |
| D7 | `evolve wave latency` prints the slot use, the lane time by phase, the model and host split and the gate time of a wave. | research §7 | A script outside the repository: no one can run it again. |

### Consequences

- Good: a lane that edits `internal/core` no longer holds the rest of the backlog.
- Good: build and gates take less time in each lane, so a wave ends sooner and a lane runs more cycles.
- Bad: D1 can admit two lanes whose changes collide. The second ship then rebases and runs its gates again. D2 measures this first.
- Bad: D4 and D5 spend more of the Claude week window. The headroom threshold bounds it.

### What changes our mind

- In shadow, one in five or more of the D1 admissions ends in a composed-gate failure. Then D1 stays at shadow, and A4 is the next design.
- A controlled run shows that claude builds do not take less model time than agy builds for the same task. Then D4 returns to agy first.

## 5. Components and order

| # | Component | Home | Route |
|---|---|---|---|
| W0 | `evolve wave latency` (D7) | `cmd/evolve`, `internal/lanetime` | lane |
| W1 | Optimistic admission at shadow (D1, D2) | `internal/admission` | lane |
| W1b | The ship record of a composed-gate failure between two lanes that only D1 admitted (D2) | `internal/phases/ship`, `internal/orchestrator` | console, before W2 |
| W2 | The move of W1 to enforce (D3): `fleet.orchestrator.admission`. Inbox item `wave-latency-w2-admission-enforce`, an operator decision (2026-10-27). | `.evolve/policy.json` | operator, after one wave and W1b |
| W3 | Claude first for the builder now (D5) | `.evolve/policy.json` through `evolve cli-routing set` | console, at the next boundary |
| W4 | The headroom-aware family order (D4) | `internal/cliroute`, `internal/usageprobe` | console |
| W5 | One verdict store for the floor and the ship (D6). The audit does not write the store, because its test runs are tagged `acs` or `integration`, and these runs are never cacheable. | `internal/testverdict`, `internal/core`, `internal/phases/ship` | console |

## 6. Verification

- **W0:** on the run dirs of wave 133 the report prints an average of 2.26 live lanes and build as the largest phase.
- **W1:**
  - with a running lane that edits `internal/core`, a candidate that edits `internal/router` is admitted;
  - two candidates that edit one package still never run at once, and the hub rule is unchanged;
  - at shadow, the admitted set is unchanged, and the shadow records the new admission.
  - the shadow records each held todo once for each holder in a pool run, with the package where the edit meets the reach;
  - at enforce, the supply census and the wave shadow count by the same rule as the pool.
- **W1 status (2026-10-20):** shipped by lane cycle `ca763e7c2` (key `fleet.orchestrator.admission`, signal `LOOP_ORCH_ADMISSION_SHADOW`). A follow-up adds the once-for-each-pair shadow, its `reason` field, and the rule in the census and the wave shadow. W1b is built (inbox item `wave-latency-w1b-ship-record-shared-edit-admissions`): see the next item.
- **W1b:**
  - at `enforce`, a lane that only the optimistic rule admits carries the holder of the reach rule in `EVOLVE_FLEET_REACH_HOLDER`, and the pool publishes `LOOP_ORCH_ADMISSION_OPTIMISTIC`;
  - the first composed-gate failure or rebase conflict of that lane publishes one `LOOP_ORCH_OPTIMISTIC_ADMISSION_FAILED` with the todo, the holder and the gate;
  - `evolve wave status` prints the failures over the admissions of the wave, which is the D3 rate. The composed-tree gate does not change.
- **W4:**
  - with the week window at 14% and no lane-time measure, the builder chain starts with claude;
  - at 60% claude leaves the chain head;
  - with a measure, the family with the shorter lane time to a PASS goes first;
  - when the usage probe fails, the chain keeps the policy order.
- **W5:**
  - a package that the floor tested green is skipped at the ship on the same key;
  - a package with a changed input, toolchain or flag is run;
  - a stored FAIL is never reused;
  - the audit writes no record, because its test runs are tagged `acs` or `integration`, and these runs are never cacheable;
  - a shadow mismatch blocks the move to enforce, and `evolve verdicts wipe` empties the store.
- **Wave level:** after W1 to W5, measure the next three waves. The average live lanes must rise above 2.1, and the ships per hour above 1.4 (§1).

## 7. Limits

- The supply limit of F2.6 stays. Most of the inbox is console-owned, so a wider admission cannot fill slots that have no admissible work.
- D1 trusts the composed-tree gate of the ship. A defect that the tests do not cover can still pass it.
- The lease does not guarantee one ship at a time: a lane whose context ends in the wait ships unleased. Since 2026-10-19 the ship phase holds the lease over the binding check and the push. A fleet-rebase recovery holds it over the rebase, the composed-tree gates and the re-ship ([internal-shipwindow](../architecture/packages/internal-shipwindow.md)).
- The model time of D4 is an estimate from different tasks (F3.3).

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| W0 `evolve wave latency` | done | [#997](https://github.com/mickeyyaya/evolve-loop/pull/997) ([`77e4ed2`](https://github.com/mickeyyaya/evolve-loop/commit/77e4ed2e7719a576afd9453f95decf1c6e2cfc2a)); `go/internal/lanetime` | none (consumed) |
| W1 optimistic admission at shadow | done | cycle commit [`ca763e7`](https://github.com/mickeyyaya/evolve-loop/commit/ca763e7c23214c70449e0e704ce09e116057f4b2) | none (consumed) |
| W1b ship record of optimistic admissions | done | [`d876329`](https://github.com/mickeyyaya/evolve-loop/commit/d87632964e7c6aec3f6f84c4b87420169b766093) | none (consumed) |
| W2 admission to `enforce` | done | [#1243](https://github.com/mickeyyaya/evolve-loop/pull/1243) ([`3b69714`](https://github.com/mickeyyaya/evolve-loop/commit/3b69714c8)); `.evolve/policy.json:133` | none |
| W3 claude first for the builder now | superseded by W4 | The builder chain in `.evolve/policy.json` is now agy, agy-claude, claude; W4 orders by headroom | none |
| W4 headroom-aware family order | done | [#999](https://github.com/mickeyyaya/evolve-loop/pull/999) ([`1f0de9f`](https://github.com/mickeyyaya/evolve-loop/commit/1f0de9fc029642a6c2ab8813366b5c4681a18e4f)) | none (consumed) |
| W5 shared verdict store | built at stage shadow | [#998](https://github.com/mickeyyaya/evolve-loop/pull/998) ([`b44bb1b`](https://github.com/mickeyyaya/evolve-loop/commit/b44bb1bdb4a164436c4112619b27e190fc46a604)); `go/internal/phases/ship/scanshadow.go` | none: the move to enforce has no item |

The W5 ship still runs at stage `shadow` as far as the code shows. No `.evolve/policy.json` key for the store stage was found, so the stage is unverified. The move of the ship to `enforce` after one wave with 0 mismatches has no open inbox item. A follow-up draft is written. The wave-level goal (above 2.1 live lanes, above 1.4 ships per hour) has no recorded measure: unverified.

## Addendum 2026-11-29: the breach of waves 173 to 192

- **Inbox item:** `latency-wave-breach-from-wave-173` (route `console-manual`, cycle 2705 ended `code-audit-fail`). It says: "find where the live lanes or the host gate time went, and fix the cause at its source."
- **Status:** design. No code is built. This addendum does not change §1 to §7 above.
- **Scope:** the cause of the breach run, and the components that name and fix it. The alert that files one item for each run, and not for each wave, is the separate draft `wave-latency-breach-alerts-once-with-an-owner` (decision D8 of [wave-stall-detection-and-verification-capacity-2026-11](wave-stall-detection-and-verification-capacity-2026-11.md)). This addendum reuses it and does not repeat it.

### Terms used in this addendum

- **Free slot-hours:** capacity slot-hours minus used slot-hours of a wave (`go/internal/lanetime/slots.go`).
- **Idle cause:** the typed `cause` field on `LOOP_ORCH_POOL_IDLE` and `LOOP_ORCH_POOL_UNDERFILLED` (`go/internal/orchestrator/idle_cause.go:53`).
- **Host share:** host time minus lock wait, over the span time of all phases. The check names it "gate share" (`go/internal/lanetime/check.go:139`).

### A1. What the measurement shows

I ran `evolve wave latency --wave N --json --project-root runtime` for waves 173 to 192 on 2026-11-29. I did not run `--check`, because `--check` files an inbox item. The idle hours come from `LOOP_ORCH_*` signals of each wave pid in `.evolve/signals.ndjson`, summed by the `cause` field with the rule of `go/internal/lanetime/idle.go:11`.

**F-A1.1** Wave 192 (cycles 2660 to 2664, 10h41m) had 1.43 live lanes of 5. It used 15.30 of 53.39 slot-hours, which is 28.7%. The host gate share was 46.5% and the lock wait 4.5%. These are the figures of the item.

*Implication:* the item reports wave 192 correctly. The check is not wrong about this wave.

**F-A1.2** In wave 192 the free slot-hours are 38.1. The idle cause `bench` holds 38.0 of them. The pool fell from 4 live lanes to 1 live lane between 05:56Z and 08:11Z, and stayed at 1 until 13:40Z. Every `LOOP_ORCH_POOL_UNDERFILLED` event of the wave carries `ready=3`. The supply signal at the start says "31 admissible of 304 item(s), window 5".

*Implication:* the live-lane breach of wave 192 has one cause, and the pool had ready work. Quota pause, brake and supply shortage do not explain it.

**F-A1.3** Free slot-hours by cause, waves 173 to 192 (the table lists the 8 waves where one cause is above 40 slot-hours, plus wave 192):

| Wave | Live share | Largest idle cause | Slot-hours |
|---|---|---|---|
| 173 | 28.8% | `family_held` | 63.6 |
| 174 | 38.8% | `bench` | 66.7 |
| 177 | 14.5% | `bench` | 70.9 |
| 178 | 26.8% | `bench` | 41.5 |
| 180 | 28.5% | `family_held` | 67.8 |
| 181 | 26.0% | `bench` | 68.0 |
| 190 | 20.0% | `supply_empty` | 20.1 |
| 192 | 28.7% | `bench` | 38.0 |

`bench` or `family_held` is the largest cause in 12 of 20 waves. Waves 185, 188 and 189 had 88% to 93% live share and still breached, on the host share only.

*Implication:* one cause does not explain the run. Two lanes of work exist: the live-lane floor and the host share.

**F-A1.4** The label `bench` is a result of elimination, not a measurement. `idleCause` returns `CauseBench` when no earlier case matches and `p.benched()` is true (`go/internal/orchestrator/idle_cause.go:71`). `dispatchBenched` is true when any active `clihealth` entry blocks dispatch (`go/cmd/evolve/cmd_loop_orchestrator.go:75`, `go/internal/clihealth/clihealth.go:120`). The `Benched` function is used for the label only (`go/internal/orchestrator/pool.go:52`; `grep Benched` finds no other use in `pool.go`). The event does not name the entry.

*Implication:* no reader can say from the signal which family blocked a lane, or if a benched family is the true reason. The cli-health file today shows `agy` and `agy-claude` benched with reason `usage_probe` ("week window 100% used"). That is the state of 2026-11-29, not of 2026-11-27, so it only suggests a quota cause. Unverified for wave 192.

**F-A1.5** The host share was above 25% in all 20 measurable waves. The range is 32.7% (wave 177) to 68.6% (wave 175). The ship phase alone is 3.6% to 46.2% of span time. The ship phase has no model time, so all of it counts as host time (`go/internal/lanetime/phases.go:118`). In wave 192 the host time is 4h18m in build, 1h49m in audit and 1h32m in ship.

*Implication:* the "gate share" is the share of all time that is not a model call. It includes the ship push, the rebase and the lease wait. It is not the share of gates.

**F-A1.6** The ceiling of 25% was set below the baseline that it came from. The research measured host time at 28% of lane time for cycles 1930 to 1983 ([wave-latency-2026-10 F3.2](../research/wave-latency-2026-10.md)). The policy default is 0.25 (`go/internal/policy/wave_latency.go:17`). The measured range today is 32.7% to 68.6%, so the metric has never passed in the 20 waves that have dispatch signals.

*Implication:* the alarm cannot clear. A measured baseline of 28% against a 25% ceiling means the bound was a target for a later cut, not a calibrated limit. Waves before 173 report no phase data (the `warning: 97 phase outcome(s)` of the tool), so I cannot say if any earlier wave passed.

**F-A1.7** The check has no cause. A breach reason holds two percentages (`go/internal/lanetime/check.go:133`, `check.go:139`). `IdleUse` exists and `pipelinerates` already reads it (`go/internal/pipelinerates/waveflow.go:83`), but `Check` and the item text do not (`go/cmd/evolve/cmd_wave_latency_check.go:92`). The item says "find where the live lanes went", so each console reader must run the same analysis by hand.

*Implication:* this is the defect at the source of the item. The check finds a symptom and does not name the cause, so the 17-wave run files an item that no builder can act on. Cycle 2705 ended `code-audit-fail` on this item.

### A2. Outside practice

- **P1** The OEE method splits lost time into typed losses: availability, performance and quality, with six named losses. A plant improves the largest named loss, and it does not tune the OEE target to the measured value. [Six big losses](https://oee.com/oee-six-big-losses), searched 2026-11-29. I read the search summary only.
- **P2** The Google SRE Workbook chapter on alerting on SLOs derives a threshold from the budget that a burn rate consumes in a window. It does not set a threshold from the measured baseline. [Alerting on SLOs](https://sre.google/workbook/alerting-on-slos/), searched 2026-11-29. I did not open the chapter; the summary came from secondary sources.
- *Implication (synthesis):* P1 supports a typed cause on each free slot-hour, which F-A1.7 lacks. P2 says a bound must come from a stated objective. The 25% ceiling has none (F-A1.6), so it is an operator decision after the cause data exists.

### A3. Candidate designs

Each criterion scores 1 (poor) to 5 (good). The criteria are fit to the acceptance of the item, risk of weakening a gate, and change size.

| Design | Fit | Gate risk | Change | Total |
|---|---|---|---|---|
| X1. Tune the two bounds to the measured values | 2 | 1 | 5 | 8 |
| X2. Fix each source blind (bench, ship, build gates), no new measure | 2 | 4 | 2 | 8 |
| X3. Attribute first: the verdict names the idle cause and the host time by phase, with no change to any bound. Then fix the largest named cause. | 5 | 5 | 3 | **13, chosen** |
| X4. Exempt the causes `bench`, `operator_stop` and `supply_empty` from the live-lane floor | 3 | 1 | 4 | 8 |

### A4. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D8 | Change no bound and no exemption in this design. The verdict gets additive fields: `idle_hours` by cause, `top_idle_cause`, and `host_by_phase`. The breach reason names the top cause and its slot-hours. | F-A1.1 to F-A1.3, F-A1.7, P1 | X1: it hides a real loss and it is a gate-config change that needs the operator. X4: a quota bench is a pipeline loss, and F-A1.4 says that the label is unverified. |
| D9 | The pool event names the benched entries. `LOOP_ORCH_POOL_IDLE` and `LOOP_ORCH_POOL_UNDERFILLED` with cause `bench` carry a `benched` field with each blocking entry as `family(reason)`. | F-A1.4 | Keep the label: the next run still needs a manual search. |
| D10 | A red test first decides if `bench` is a real blocker. A pool with `ready=3`, one benched family and a free family must launch. If it launches, the label is wrong and `idleCause` gets a new cause. If it does not launch, the pool has a defect that D11 fixes. | F-A1.2, F-A1.4 | Assume a quota cause: unverified. |
| D11 | The component of the largest named cause gets its own item and red test. This addendum does not name the fix, because the cause is not yet proven. | F-A1.2 | A fix now: cycle 2705 shows a blind build fails the audit. |
| D12 | The 25% host share ceiling and the 80% floor stay as they are until D8 gives three waves of cause data. Then the operator decides: keep, split the host share into gates and ship, or move the bound. This is an open decision for the operator, and no builder edits `policy.json`. | F-A1.5, F-A1.6, P2 | Move the bound in a build: classifier and the rule never to weaken a gate. |

### Consequences

- Good: the next breach item says which cause holds the idle hours, so a builder can act.
- Good: no bound moves, so the check cannot hide a loss.
- Bad: wave 192 stays in breach until a wave with fewer free slot-hours passes. The acceptance "the newest wave is ok or left out" cannot hold by a code change alone.
- Bad: D12 waits for data, so the alarm stays on for about three more waves.

### What changes our mind

- D10 shows that the pool launches with a benched family. Then `bench` is a wrong label, and the live-lane breach has a different cause. Re-read F-A1.2 with the new cause.
- The host share split shows that the ship phase is above 60% of the host time. Then the ceiling applies to the wrong quantity, and D12 recommends a gates-only share.

### A5. Components

| # | Component | Home | Route | Depends on |
|---|---|---|---|---|
| L1 | Idle attribution in the verdict (D8) | `go/internal/lanetime/check.go`, `idle.go` | lane | none |
| L2 | Host time by phase in the verdict (D8) | `go/internal/lanetime/check.go`, `phases.go` | lane | none |
| L3 | The item text names the top cause (D8) | `go/cmd/evolve/cmd_wave_latency_check.go` | console | L1, L2; the in-flight change that claims this file |
| L4 | The `benched` field on the idle events (D9) | `go/internal/orchestrator/idle_cause.go` | lane | none |
| L5 | The launch test with a benched family (D10) | `go/internal/orchestrator/pool_test.go` | lane | L4 |
| L6 | The fix of the named cause (D11) | decided after L1 and L5 | console | L1 to L5 |
| L7 | The operator decision on the bounds (D12) | `.evolve/policy.json` | operator | three waves with L1 and L2 |

### A6. Red tests and acceptance

| # | Red test (must fail before the build) | Acceptance |
|---|---|---|
| L1 | `TestCheck_ABreachNamesTheTopIdleCauseWithItsSlotHours`: a wave with samples that carry `cause=bench` for 38 of 38.1 free slot-hours gives `Verdict.TopIdleCause == "bench"` and a reason that holds `bench`. `TestCheck_IdleHoursSumToFreeSlotHours`: the sum of `IdleHours` equals capacity minus used within 0.1. | A replay of wave 192 prints `bench 38.0`. The status, `LiveShare` and `GateShare` of all 20 waves are the same as before (a table test over the figures of F-A1.3). |
| L2 | `TestCheck_HostByPhaseSumsToTheHostTime`: build, audit and ship host times of a fixture sum to `host`. `TestCheck_GateShareValueIsUnchanged`: the old `GateShare` number does not move. | Wave 192 prints build 4h18m, audit 1h49m and ship 1h32m of host time. |
| L3 | `TestLatencyBreachItem_SummaryNamesTheTopCauseAndTheLargestHostPhase`. | The summary of a new item names the cause. `evolve wave latency --check --json` has the new fields, and the old fields are unchanged. |
| L4 | `TestPoolIdle_BenchCauseNamesTheBlockingEntries`: the event has `benched=agy(usage_probe)`. | The signal of a replayed wave names each entry. A pool with no benched entry adds no field. |
| L5 | `TestPool_LaunchesAReadyTodoWhileOneFamilyIsBenched`. | The test fails or passes, and the result decides D10. Name the result in the commit body. |

Each lane build also runs the whole-tree ratchets and the CI floor of the standing rules. L1, L2 and L4 touch no file that another lane claims. L3 waits for the claimed file.

### A7. Limits

- The idle hours of A1 are my sums over the signal file, not the output of a verb. L1 turns them into a verb output. The wave 192 sum (38.0 of 38.1) matches `evolve wave latency` (53.39 minus 15.30).
- F-A1.4 shows a label, not a cause. The family that blocked wave 192 is unverified.
- Waves before 173 have no phase data, so no earlier wave can show that the check ever passed.
- The item `latency-wave-breach-from-wave-173-ac-1-console` points at `go/internal/acssuite/golane.go`, which no part of this design needs. The console must confirm that this path is not the cause of the audit failure of cycle 2705. Unverified.
