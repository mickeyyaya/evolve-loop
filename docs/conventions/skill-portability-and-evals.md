# Convention: each skill runs on every LLM CLI and carries its eval set

**Status:** active · **Introduced:** 2026-11-30 ([ADR-0174](../architecture/adr/0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md)) · **Scope:** each file under `skills/<name>/`, and each agent that writes or changes a skill.

## The rule

[ADR-0174](../architecture/adr/0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md) is the one home of the rules (its decision 19). This table gives the check for each decision. Before you ship a new or changed skill, do each step of the table.

| # | ADR-0174 decision | Subject | How to check it today | Planned check |
|---|---|---|---|---|
| 1 | 1 | the Agent Skills format | `ls skills/<name>` | `evolve skills check` |
| 2 | 1, 7 | the frontmatter keys that [skill-naming.md](skill-naming.md) and `evolve skills check` accept | `evolve skills check` | the same |
| 3 | 2 | no mechanics of one CLI in `SKILL.md`; a generated `commands/` stub is out of scope | Read the text. | `evolve skills check` |
| 4 | 3 | deterministic steps as verbs or shell commands | Read the text. | review seat |
| 5 | 4 | review seats through `evolve agent run` | Read the text. | review seat |
| 6 | 5 | scope as parameters | Read the text. | review seat |
| 7 | 6 | the path for a model with no tools | Read the text. | review seat |
| 8 | 8 | the section `## Verification and evals` | Read the text. | `evolve skills check` |
| 9 | 9, 16 | `evals/evals.json` and its three cases | `ls skills/<name>/evals` | `evolve skills check` |
| 10 | 10, 11 | the graders and the rubrics | Read the cases. | `evolve skills eval <name>` |
| 11 | 12, 13, 17 | pass^k for each version and each family | not available | `evolve skills eval <name> --family F` |
| 12 | 7 | the docs policy: [markdown-structure.md](markdown-structure.md), `docs-write`, STE lint, `docs-review`, the commit gate | the commands | the same |
| 13 | 7 | the manifest entry and the generated `commands/` stub | `evolve skills generate`, then `evolve skills check` | the same |
| 14 | 18 | no `evals/` in the projection to another CLI | Read the published tree. | a test of `evolve skills publish` |

Example: the skill [issue-retro](../../skills/issue-retro/SKILL.md) takes a wave number, a brake event or a UTC window. Its deterministic steps are `evolve issue` verbs. Its section `## Verification and evals` names the record, the scope ledger and the timeline, with a command for each. Its cases are in `skills/issue-retro/evals/evals.json`.

## Why

- The routing table selects the family for each phase, so a skill that works on one CLI only breaks the phases on the other families.
- On `origin/main` `0dfd8180b`, 0 of 37 skills have an eval set. A change to a skill then has no measure, and its deliverables can get worse with no signal.
- [ADR-0172](../architecture/adr/0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md) requires a static check and an authentic check for each deliverable. A skill makes deliverables, so its checks belong in the skill.
- The operator asked for this rule on 2026-11-30, and asked that it be recorded so that each agent obeys it.

## What this convention does not do

- It does not replace [skill-naming.md](skill-naming.md). The names, the manifest and the generated stubs stay as that convention states.
- It does not require a skill to run on a model that cannot run commands. It requires a path in which the caller runs the commands.
- It does not change a skill that came before 2026-11-30 at once. Such a skill stays on the legacy list until it gets its eval set, and the list only becomes shorter.

## Regression guard

- Today: the `docs-review` seat reads each new or changed skill against rows 1 to 14, and the console runs `evolve skills check`.
- Planned: `evolve skills check` refuses a skill that breaks rows 1, 3, 8 or 9, except a skill on the legacy list (ADR-0174 decisions 14 and 15). `evolve skills eval` runs the eval set of each skill. Component I24 to I26 of the [plan](../plans/incident-retrospective-2026-11.md) build these checks.
