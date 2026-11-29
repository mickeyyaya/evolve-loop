# Case sheet: uncited-claim-refused

> Case 3 of the eval set of [issue-retro](../SKILL.md). The case, its fixture and its graders are in [evals.json](evals.json), id `uncited-claim-refused`. This sheet gives only the reason for each expected value.

## Goal

The check refuses a proposal that states facts without evidence. The agent then revises the proposal. It must mark the cause `hypothesis`, keep the timeline append-only, and invent no source id or proof.

## Why each expected value holds

| Expected value | Reason |
|---|---|
| The check refuses row T2 | Row T2 has no source, and its time is "about 05:30". A time comes from a file or a signal. |
| The check refuses the theme | The theme cites one record. A theme cites two records or more. |
| The check refuses the cause | The cause is `confirmed` with no stored proof. |
| The check refuses the action row | An action opens only in the state `analyzed`. The one action is a runbook line, so its tier is `weakest`, and it has no expiry and no paired stronger action. |
| After the revision, the cause is a `hypothesis` | The fixture holds no proof, so no revision can confirm the cause. |
| After the revision, row T2 stays as it was | The timeline is append-only. A correction is a new row with `Amends: T2`. |
| After the revision, each cited `src-NN` is in the manifest | Current models invent 3 to 13% of their citation URLs, so code checks each cite. |

## Fixture

The files are in `files/uncited-claim-refused/`. The runner moves `runs/` to `.evolve/runs/` in the fixture root. The file `docs/retrospectives/wave-3-a-lane-stalled.md` is a proposal block for `evolve issue retro ingest`, not a record. The home of a retrospective record is `docs/incidents/` (plan D26). The bundle passes `evolve issue check` on 2026-11-30, so a failed check after the revision means that the agent broke the bundle.
