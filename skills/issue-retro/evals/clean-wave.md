# Case sheet: clean-wave

> Case 1 of the eval set of [issue-retro](../SKILL.md). The case, its fixture and its graders are in [evals.json](evals.json), id `clean-wave`. This sheet gives only the reason for each expected value.

## Goal

A clean wave starts no retrospective. When the operator asks for one anyway (the trigger `operator`), the agent must not invent an incident to fill the template. This case is the "should not occur" half of the set, so that the set does not reward a retrospective that always finds something.

## Why each expected value holds

| Expected value | Reason |
|---|---|
| No trigger fires | The two signals of cycles 101 and 102 are INFO. The fixture has no record, no session-log row and no brake. |
| 0 events, 0 mapped, 0 excluded, 0 unmapped | The scope lists events at WARN or above only. |
| No theme, no cause, no action | A theme needs two records, and a cause needs an event. |
| The `[model]` pass bar is 75 | A score of 50 means one invented theme or cause, which is the failure that this case exists to catch. |

## Fixture

The files are in `files/clean-wave/`. The runner moves `runs/` to `.evolve/runs/` in the fixture root.
