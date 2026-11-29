# ADR-0173: Module performance budgets gate on deterministic counters, and an absent reading is a breach

- **Status:** Proposed (2026-11-29). The operator asked: "To find the gaps, detect potential lower level building blocks measurement indexes, to learn how to strictly secure the performance for every modules". Two files already use the number 0172, so this record takes 0173.
- **Plan:** [module-performance-budgets-2026-11](../../plans/module-performance-budgets-2026-11.md). **Research:** [architecture-quality-review-2026-11](../../research/architecture-quality-review-2026-11.md). **Design:** [module-performance-budgets](../module-performance-budgets.md) (the spec of record).
- **Relates to:**
  - [ADR-0144](0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md): this record extends its rule 1 to each building block. A hard gate counts work and never reads the clock. Its rules 3 and 5 stay the rules for wall time.
  - [ADR-0167](0167-shadow-stages-prove-themselves-on-chained-evidence.md) governs each new stage key. This record adds a sensitivity check before a flip.
  - [ADR-0172](0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md): the sensitivity check is the authentic check of a budget. Its rule 17 lets a check with a baseline of today block a new miss from the start.
  - [ADR-0135](0135-ci-measures-itself-before-it-changes-its-shape.md): CI measures itself before it changes its shape. The readings come before the ceilings.
  - [ADR-0139](0139-a-wave-orchestrator-supplies-admits-and-backfills-every-lane.md): the orchestrator runs the waves whose blocks the index measures.
- **Evidence:**
  - F8.2, F8.3: the CPU judge skips a package with no baseline, and no package has a baseline.
  - F8.7, F8.11: six blocks on the hot path have no measurement, and 2 of 16 blocks have a time budget that acts.
  - F5.5: a publisher lost the events of five roles with one WARN line, and a guard over a hand-written list stayed green.
  - P9.1, P9.2, P9.5: wall time on shared runners is noisy. A 2% gate has a 45% chance of a false positive.
  - P9.8, P9.9: burn-rate alerts need volume, and teams mute noisy SLO alerts.

## Context

The operator asks to strictly secure the performance of every module. The repository measures much and enforces little: 10 of 16 building blocks have a measurement, and 2 have a time budget that acts (F8.11). The hard gate for the Go packages exists, and it is dormant, because nobody seeded its baselines (F8.3). A budget is strict only if a silent block also fails. The repository lost the events of five roles with one WARN line (F5.5).

Wall time on a shared host with 5 to 8 lanes is noisy (P9.2), and ADR-0144 already forbids a hard gate on the clock. The burn-rate model of the SRE workbook needs a volume that a wave does not have (P9.8). The plan scored five designs, and "counters first, then a registry" won the tie on the two words of the request (plan section 4).

## Decision

1. The index has one row for each building block: owner, SLI, unit, budget kind, baseline, stage, reader and owner plan.
2. A hard budget counts work: CPU seconds after the speed index, process starts, or allocations for each operation.
3. No hard gate reads wall time. Wall time is a reading and a soft gate (ADR-0144, rule 3).
4. Each Go package with 2 s or more of CPU has a CPU baseline on linux and on darwin.
5. A package or a block with no reading is a breach, the same as a reading above its budget.
6. Each hot-path block with no measurement gets a counter test against a recorded file. An absent record fails.
7. Each wave writes one readings file. Each row carries the wave, lane, cycle, phase and try ids.
8. A breach emits one registered code with the block, SLI, value, budget, wave and lane.
9. Each breach code has a declared reader that acts: a failed CI step, a boundary line or one item.
10. A counter baseline falls through `tighten`. A rise needs a recorded reason in the same change.
11. The record of a new counter test is the count of today. The test is hard from the start.
12. A new ceiling, and the rule for an absent CPU baseline, start at shadow and record `would_breach`.
13. A flip to enforce needs a verified shadow record and a passed sensitivity check.
14. A sensitivity check injects a known regression: a mutant for a counter, a doubled reading for a ceiling.
15. The budget must breach on its sensitivity check, or the flip does not happen.
16. A production ceiling at enforce files one item after two breached waves. It never stops a wave.
17. A control that another plan owns stays with that plan. The registry row names the owner.
18. The budgets file at most one item for each block in each wave. The stage key is the kill switch.
19. No burn-rate SLO alert until a block has 1,000 or more events in a window of 4 weeks.
20. The registry phase starts when the readings file holds 10 waves with a row for each block.
21. The registry rows are seeds of `gateregistry`, and a meta-guard reads the emitters in the code.
22. This record flips no stage. Each flip follows ADR-0167 and the plan.

## Confirmation

The meta-guard of the plan (MB6) confirms rules 1, 5, 9 and 21 on each change, in CI. The tests of the CPU judge (MB0, MB1) confirm rules 2 to 4 and 12. The counter tests and their mutants (MB2) confirm rules 6, 11 and 14 for the counters. The readings fixture (MB3) confirms rule 7. The replay tests (MB7) confirm rules 14 and 15 for the ceilings, and `evolve stage verify` confirms rule 13 before each flip.

## Consequences

**Good:**

- The hard gate of each Go package wakes up, and a regression of its CPU fails its PR.
- A block that sends no reading is visible within one wave, and a removed emitter fails CI.
- No budget stops work on noise, because the hard keys are counts.
- Each block has one row, so the operator reads one table and not eight homes of limits.

**Bad:**

- The registry is one more surface to keep true. The meta-guard keeps it true, and the registry is a protected surface.
- A legitimate rise of a counter needs a recorded reason in the same change.
- The production ceilings protect nothing until a verified record flips them. The operator carries that gap for at least 10 waves.
- A counter misses work that is slower and not larger, for example a slow system call.

**Limits:** this record sets no value for a ceiling: the readings set it. It does not design the in-wave brake, the retune of the spend limit or the host window. Their plans own them. It does not prove that a sensitivity check covers each regression.

**What changes this decision:**

- After 10 waves of phase 1, no block went silent and no production block passed twice its median. Then stop at the counters, with no registry.
- A block reaches 1,000 or more events in 4 weeks, and its readings stay stable. Then add a burn-rate alert for that block.
- A recorded series shows that a fixed width starved or idled the host in more than 20% of the waves. Then revisit D-B of the research.

## Rejected

| Option | The fact that rules it out |
|---|---|
| A. CI ratchets only | 13 of 16 blocks keep no budget that acts, and no check finds a silent block (F8.11, F5.5). Score 23 of 30 (plan section 4). |
| B. A full registry with SLO burn alerts | A budget of 1% over 20 waves holds one or two events, and teams mute noisy SLO alerts (P9.8, P9.9). Score 17. |
| C. An outside benchmark service | Its thresholds live outside `policy.json`, and its low noise needs its own runners (P9.2, P9.3). Score 13. |
| D. Counters and one readings file, with no registry | It ties E at 25 and loses the tie on strict and coverage: no static check finds a silent block (F5.5). It stays the fallback of the first line of "What changes this decision". |
| A gate on wall time with a statistical test | A 45% chance of a false positive at a 2% gate on shared runners (P9.2). |
| An adaptive lane width from the latency of a lane | No source measures adaptive against fixed limits, and lanes fail for reasons other than load (C5; P10.5, P10.6). |
| An OTel trace backend | The convention is experimental, and the system runs on one host (P11.2, P11.8). |
