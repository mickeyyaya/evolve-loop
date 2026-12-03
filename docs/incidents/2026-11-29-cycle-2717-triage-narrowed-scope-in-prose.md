---
schema: incident-record/1
id: 2026-11-29-cycle-2717-triage-narrowed-scope-in-prose
title: "Cycle 2717 failed as intent-malformed: triage narrowed the scope in prose and wrote no deferred_acceptance card, so criteria 2 and 5 stayed graded"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: [ORCHESTRATOR_AUDIT_REPAIR_GRANTED, ORCHESTRATOR_AUDIT_REPAIR_DECLINED, ORCHESTRATOR_CYCLE_FAILED, INBOX_ITEM_ROUTED_CONSOLE]
prs: []
items: [event-notification-protocol-e12-poller-migrations]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# Cycle 2717 failed as intent-malformed: triage narrowed the scope in prose and wrote no deferred_acceptance card, so criteria 2 and 5 stayed graded

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

Cycle 2717 took the item `event-notification-protocol-e12-poller-migrations`. Triage committed only the part that a lane can build, and it wrote that narrowing in prose (`src-03`). It wrote no `## deferred_acceptance` card, and its decision records `"deferred":[]` (`src-04`). The Task Contract thus graded all five criteria, and criteria 2 and 5 failed as undelivered (`src-02`).

The cycle ran two build rounds and two audits from 08:24:08 to 17:22:26, 8 h 58 min, and it failed as `intent-malformed` at 17:22:26 (`src-06`). The item went to `console-manual` with the fix type `reintent` (`src-05`). The retrospective classes the pattern as systemic, with earlier cycles 2352, 2622, 2646, 2703 and 2705 (`src-01`). **Class: systemic.**

## Trigger and level

- **Trigger:** the signal `ORCHESTRATOR_CYCLE_FAILED` of cycle 2717 at 17:22:26.932, "final verdict FAIL" (`src-05`).
- **Impact:** code that the audit verified did not ship. The audit states 14/14 ACS predicates PASS and fixes of the round-1 defects M1 and M2 (`src-02`). The cycle spent two build rounds and two audits.
- **Level:** record, class systemic. The retrospective links the same pattern to 5 earlier cycles, and 2 of them are in wave 194 (`src-01`, `src-07`).

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 08:24:08.378 | Scout starts. | `src-06` |
| 08:25:38.326 | Triage starts. | `src-06` |
| 08:26:20.581 | Triage passes. Its report commits the buildable part, and it states that the guard-list edit "goes to the console. Auto-picked: narrowed scope". | `src-06`, `src-03` |
| 08:42:00.718 | The first build round starts. It passes at 09:42:55.061. | `src-06` |
| 10:30:30.179 | The first audit fails. | `src-06` |
| 10:30:30.597 | The orchestrator grants a repair round through TDD: "policy code-audit-fail ⇒ retry-with-fix". | `src-06` |
| 10:41:40.567 | The second build round starts. | `src-06` |
| 16:30:58.706 | The second build round passes. The spend signal reads 188.9 of 90 LLM minutes (shadow, `would_stop`). | `src-06` |
| 17:19:48.063 | The second audit fails. Criteria 2 and 5 are "undelivered, not deferred". | `src-05`, `src-02` |
| 17:19:48.066 | The orchestrator declines a repair round: "declared class intent-malformed maps to defer-or-quarantine, not a retry". | `src-05` |
| 17:22:26.932 | The cycle fails: "final verdict FAIL". | `src-05` |
| 17:22:27.157 | The inbox routes the item to `console-manual`: "category intent-malformed, fix_type reintent". | `src-05` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`. The ids `src-01` to `src-05` are the ids of the manifest of the bundle `bundles-wave194/2026-11-29-cycle-2717-triage-narrowed-scope-in-prose/`, where each copy is `src-NN-<file>`. The copies `src-01` to `src-03` each redact one challenge token, so their sha256 differs from the `source_sha256` of the manifest. The row of each other source names its place.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `retrospective-report.md` of cycle 2717 | `eae5b20528459399b324950956e3c1dd91b6805cf956a2948945ee726decdd24` |
| `src-02` | `audit-report.md` of cycle 2717, round 2 | `9d9463889f325645c7d5f1d4085d4bd110961ada8870bcf27d8384ce529fd7ea` |
| `src-03` | `triage-report.md` of cycle 2717 | `2c53efb2d0247fccf2d5f750e03b3360d0217eb50417a4586a99fa08f4d43978` |
| `src-04` | `triage-decision.json` of cycle 2717 | `31a5ba764133c10756e89aa9da505c04c18c5ff6c27f69ee83d1c2ea53d7976a` |
| `src-05` | `console-tasks-194l.txt` | `34d66b9ead5d703235b39dcde3c12e4bf940693f9da6f337d922430181c8b7c1` |
| `src-06` | `signals.ndjson` of cycle 2717, as `<sha256>.signals.ndjson` | `2a25f721055bfee5de876f60d0cd11117ce6c257fa388c36f4e675fa1ec6d7cf` |
| `src-07` | `status.json`, copy `src-02` of the bundle `2026-11-29-wave-194-verify-lock-contention` | `cf2b751b48d4032ff1552142c1d2a948efd1e79a74959712e96971b643211731` |

The narrowing in prose (`src-03`, line 20) and the empty deferral (`src-04`):

```text
Scout's plan step 4 touches the protected nopoll_guard_test.go, so only the buildable part is committed; the guard-list extension goes to the console. Auto-picked: narrowed scope (policy: recommended-or-first).
"deferred":[],"dropped":[]
```

The two failed criteria of the audit (`src-02`, lines 30 and 33):

```text
| 2. `TestNoPollTimerInTheEventChannelSources` includes the migrated files and passes | FAIL (undelivered, not deferred) |
| 5. E14 moves (loop-stop `--wait`, detach boot wait, dashboard, bridge and phase pollers) and the guard extension | FAIL (undelivered, not deferred) |
```

The route (`src-05`):

```text
INBOX_ITEM_ROUTED_CONSOLE: route-console: 'event-notification-protocol-e12-poller-migrations' is now console-manual — cycle 2717 ended by a defer-or-quarantine decision: category intent-malformed, fix_type reintent
```

## Root cause and contributing factors

The causes below are hypotheses. Two audits and the retrospective name the same gap, but no intervention ran: no triage report with the card went through a new audit.

- **Root cause (hypothesis):** triage wrote the narrowing as rationale text, not as a `## deferred_acceptance` card (`src-03`, `src-04`). The Task Contract grades each criterion unless triage defers it in that section (`go/internal/core/task_contract.go:32`). So criteria 2 and 5 stayed in the graded contract, and no lane can deliver them.
- **Why no lane can deliver them:** criterion 2 needs an edit of `go/test/structure/nopoll_guard_test.go`, a protected file (ADR-0064). Criterion 5 is the E14 work (`src-02`, line 11 and line 33).
- **Contributing factor, routing (hypothesis):** the first audit found the same gap, as the retrospective states (`src-01`, line 13). Its class was `code-audit-fail`, so the repair round went to TDD and build (`src-06`, 10:30:30.597). Neither phase can write a triage card. The first audit report is not in the bundle, so this finding of round 1 is not captured.
- **Contributing factor, the pipeline knew:** the work for both criteria was already on the console side. Triage named the guard edit as console work (`src-03`, line 10). TDD marked both criteria `console-followup` (`src-02`, line 135), and build listed both under `## Deferred` (`src-01`, line 9). Criterion 5 has its own inbox item, `event-notification-protocol-e14-push-for-other-pollers` (`src-02`, line 130). None of these is the card that the Task Contract reads.

## Analysis

- **Symptom:** the second audit failed with the class `intent-malformed` and confidence 0.85 (`src-02`, line 9; `src-01`, line 5).
- **Chain:** 1. the cycle fails ← 2. criteria 2 and 5 fail as undelivered and not deferred ← 3. the Task Contract grades each criterion that has no card (`task_contract.go:32`) ← 4. triage wrote the narrowing in prose and no card (`src-03`, `src-04`).
- **Escape:** no host gate compares a narrowing in the triage rationale with the card. A search of `go/internal/triagedecision/` at `0dfd8180b` finds no check for "narrow" or "protected". The triage prompt has the card template and a rule against a silent narrowing (`src-01`, line 12), but a prompt rule is prose.
- **Systemic class:** the retrospective links inst-L2352a (cycle 2352) and inst-L2703a (cycles 2622, 2646, 2703 and 2705) as the same pattern (`src-01`, lines 30 to 32). It also links inst-L2716b (cycles 2692 and 2716), where triage overrode a scout deferral (`src-01`, line 33). In wave 194, cycles 2703 and 2705 also failed after 3 audit rounds (`src-07`). The retrospective states that each earlier lesson put the fix in agent prose, and the pattern recurred (`src-01`, line 34).
- **Instance fix:** none. The item is `console-manual` (`src-05`). The retrospective asks the console to write the cards for criteria 2 and 5, and to salvage the verified tree (`src-01`). That salvage is not captured.
- **Class fix (open):** the retrospective recommends two items (`src-01`). The first is a triage gate that refuses a protected or narrowed criterion with no card. The second routes a triage-owned audit finding back to triage.
- **Regression test:** none yet.

## Approaches taken

1. **A repair round through TDD and build** (`src-06`, 10:30:30.597). Failed. The round fixed the code defects M1 and M2, but no phase of the round can write a triage card. The second audit failed on the same gap (`src-02`).
2. **Defer the item to the console** (`src-05`). Kept. The orchestrator declined a third round, so no more lane time went to a gap that a lane cannot close.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Add a host triage gate. It refuses a triage report in which a committed criterion names a protected path or a console narrowing, and no `## deferred_acceptance` card covers that criterion.
- Route an audit repair round to triage when the prescription names a triage action, such as a card or a new scope.
- Write the cards for criteria 2 and 5 of the item, then salvage the verified tree of cycle 2717 instead of a rebuild. Part done at the boundary of 2026-11-29: the console removed criteria 2 and 5 from the item, because the items `event-notification-protocol-e12-poller-migrations-ac-2-console` and `-ac-5-console` hold them. Then it routed the item to the lanes. The salvage of the verified tree is not done.
- The items `triage-gate-refuses-a-narrowed-criterion-with-no-deferred-card` and `audit-repair-round-routes-a-triage-finding-to-triage` hold the two class fixes.
- Count the cycles of this class in each wave, so that the retrospective triggers of ADR-0175 (PR #1946) can read the count.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the count of cycles that fail as `intent-malformed` with a narrowing in prose and no card. The target is 0 over the next five waves after the gate lands.

## Lessons

- A narrowing in prose does not change what the later phases grade. Only the card does. The triage gate of the actions makes this a host rule.
- When an audit finds a defect that only triage can fix, a repair round through TDD and build spends a full round and fails again. The route of the actions sends it to triage.
- A lesson that lives only in agent prose recurs. The retrospective links five earlier cycles to this class.
