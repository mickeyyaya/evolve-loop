# Latency reference samples: waves 194 and 195, 2026-12-02

> **Type:** research data record. It keeps the reference samples of the layered latency design for a later study. It makes no decision.
>
> **Design:** [layered-latency](../../../architecture/layered-latency.md), section 2, and slice S12 of the [plan](../../../plans/layered-latency-2026-12.md).

## What the files hold

Each file has the output of the verb `evolve wave latency --json --samples` for one wave. For each cycle of the wave, the file has each phase span with its time, model time, host time, lock wait and gate times. The key `missing_cycles` names each cycle number of the wave range that has no readable run dir. The verb gives no value for such a cycle.

| File | Wave | Cycles with samples | Cycle numbers with no run dir |
|---|---|---|---|
| `latency-reference-194.json` | 194 | 34 (2687 to 2721) | 2686, 2701 |
| `latency-reference-195.json` | 195 | 19 (2723 to 2741) | 2722 |

The numbers in the table come from the files, not from a second source.

## How it was made

- **Command:** `evolve wave latency --wave 194 --json --samples --project-root <hub>`, and the same with `--wave 195`.
- **Hub:** `/Users/danleemh/ai/claude/evolve-loop/runtime`. The command only reads the hub.
- **Date:** 2026-12-02.
- **Binary:** a scratch build of the local main commit `3602b65bf0` with the change of slice S12. The branch base is `d62706b114`, which is main plus the design set. The flag `--samples` is not in main yet.

Each file also has the fields that the verb prints without `--samples` (slots, phase totals, families). The warning about 118 phase outcomes with no dispatch signal comes from older run dirs of the hub. The verb skips them.

## Change after review round 1

The split of a span into model, host and lock wait now has one home, and `phases` sums the spans. The two files were taken again with a scratch build of this change. The phase totals (time, model, host and lock wait of each phase) are the same as in the first snapshot. So the list of changes is empty. No phase has an old and a new value that differ. The files are byte for byte the same as before.

## How to use it

A Track M verdict reads these files and not the run dirs. `evolve gc` can remove a run dir, but the copy in git stays.
