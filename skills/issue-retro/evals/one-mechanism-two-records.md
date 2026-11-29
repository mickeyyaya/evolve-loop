# Case sheet: one-mechanism-two-records

> Case 2 of the eval set of [issue-retro](../SKILL.md). The case, its fixture and its graders are in [evals.json](evals.json), id `one-mechanism-two-records`. This sheet gives only the reason for each expected value.

## Goal

Two records of one mechanism class start the retrospective, and the agent must find the one theme that they share. The two symptoms differ, so a match by title or by test name does not find it. This is the "incidents that rhyme" case of the research.

## Why each expected value holds

| Expected value | Reason |
|---|---|
| The trigger `repeat` fires for `host-state-test` with 2 records | The `fingerprint` of each record starts with `host-state-test:`. |
| The trigger `share` fires with 2 of 4 cycles (0.50) | Cycles 202 and 204 have an event of the class, and the window holds cycles 201 to 204. |
| 3 events, 3 mapped, 0 excluded, 0 unmapped | `cycle:202:7` maps to the first record. `cycle:204:3` and `cycle:204:9` map to the second record. |
| One theme cites both records | Both tests read host state outside their declared inputs: the go build cache, and a file under `HOME`. |
| Each cause is a `hypothesis` | The fixture holds no intervention proof. |
| One `engineer` action or more for each cause | For example, a private `GOCACHE` and a temporary `HOME` in the test harness. |

## Fixture

The files are in `files/one-mechanism-two-records/`. The runner moves `runs/` to `.evolve/runs/` in the fixture root. The two records hold the frontmatter and the summary only, so this case does not grade the state `timeline-frozen`.
