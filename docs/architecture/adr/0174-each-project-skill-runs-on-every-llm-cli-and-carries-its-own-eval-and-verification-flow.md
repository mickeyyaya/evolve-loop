# ADR-0174: Each project skill runs on every LLM CLI and carries its own eval and verification flow

- **Status:** Accepted (2026-11-30, the operator asked that the rule be recorded and obeyed). The checks of decisions 12 and 14 are planned; until they land, review holds the rule. ADR-0173 is reserved by another open change.
- **Plan:** [incident-retrospective-2026-11.md](../../plans/incident-retrospective-2026-11.md). **Research:** [incident-retrospective-2026-11.md](../../research/incident-retrospective-2026-11.md). **Convention:** [skill-portability-and-evals.md](../../conventions/skill-portability-and-evals.md).
- **Relates to:**
  - [ADR-0040](0040-skill-naming-and-single-source-projection.md): the skill names and the single source. This ADR keeps both.
  - [ADR-0041](0041-cross-cli-skill-publishing.md) and [ADR-0066](0066-cross-cli-plugin-install-and-manifest-schema-conformance.md): `evolve skills publish` projects each skill to the other CLIs. This ADR makes the skill text fit for that projection.
  - [ADR-0132](0132-documents-are-written-through-one-skill.md): each skill is written through `docs-write`.
  - [ADR-0145](0145-each-rule-has-one-home-and-loads-by-audience-path-action-or-failure.md): the rule of this ADR has one home in the guidance registry.
  - [ADR-0172](0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md): each deliverable has a static check and an authentic check. This ADR applies that rule to the deliverables of a skill.
- **Evidence:**
  - The operator, 2026-11-30: "for the skills built in this project, it has to be portable to any llm clis and general enough to adapted by our llm. It should also include the eval and verification flow to measure the output and deliverables". Then: "Write this in to specific policy or adr to make sure it's recorded and obeyed".
  - Claude Code, Codex, Gemini CLI and agy read the one Agent Skills format ([specification](https://agentskills.io/specification), [Gemini CLI](https://geminicli.com/docs/cli/skills/), [agy](https://antigravity.google/docs/skills)). A skill is a `SKILL.md` file with `name` and `description`, and optional `scripts/`, `references/` and `assets/` folders. Ollama reads a skill only through a harness or as prompt text ([integrate skills](https://agentskills.io/integrate-skills)).
  - The same format defines a case file `evals/evals.json` for each skill ([evaluating skills](https://agentskills.io/skill-creation/evaluating-skills)). The Claude Code runner `claude plugin eval` runs only in Claude Code ([plugin evals](https://code.claude.com/docs/en/plugin-evals)).
  - pass@k counts a case as passed when one of k trials passes. pass^k counts it as passed only when all k trials pass, so it measures reliability ([Anthropic, evals for agents](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents); τ-bench, [arXiv 2406.12045](https://arxiv.org/abs/2406.12045)).
  - On `origin/main` `0dfd8180b`, the repository has 37 skills (each `SKILL.md`, and each entry of `.claude-plugin/plugin.json`). 0 of them have an eval set, and 3 have a verification or eval section.

## Context

The pipeline runs each phase on a family that the routing table selects. A skill that uses the mechanics of one CLI, for example its subagent tool or its hooks, does not run on the other families. A skill without an eval set has no measure of its output. A change to the skill can then make its deliverables worse with no signal. ADR-0172 requires a static check and an authentic check for each deliverable, but no skill names its deliverables or their checks.

## Decision

1. Each project skill uses the Agent Skills format: `SKILL.md` with `name` and `description`, plus optional folders.
2. A skill uses no mechanics of one CLI: no subagent tool, hook, slash command or CLI-only frontmatter field.
3. Each deterministic step of a skill is an `evolve` verb or a shell command that each agent can run.
4. A skill runs a review seat through `evolve agent run <profile>`, so each family can hold the seat.
5. A skill takes its scope as parameters. A worked example shows the use; it is not the scope.
6. For a model with no tools, the model writes the judgment, and the caller runs the verbs.
7. A skill follows the docs policy: the skill naming and markdown structure conventions, `docs-write`, STE lint and docs review.
8. Each skill has a section "Verification and evals". It names each deliverable, its check command and its pass reading.
9. Each skill has an eval set at `skills/<name>/evals/evals.json`, in the Agent Skills case format.
10. An eval case grades facts with `[code]` graders and judgment with `[model]` rubrics. Each grader has a pass bar.
11. A `[model]` rubric has an "Unknown" answer and one judge for each dimension. A human sample calibrates each judge.
12. The verb `evolve skills eval <name> [--family F]` runs the eval set on each CLI family.
13. The eval report gives pass^k for each skill version and each family.
14. `evolve skills check` refuses a skill without its eval set or its verification section.
15. A legacy list names the skills that came before this ADR. The list only becomes shorter.
16. An eval set has three cases or more: a clean case, a normal case and a case to refuse.
17. "Every LLM CLI" means each CLI that the routing table can select: today Claude Code, Codex, agy and Ollama.
18. The projection of a skill to another CLI leaves out its `evals/` folder.
19. This ADR is the one home of these rules. The convention, the guidance rule and the plan cite decision numbers.

## Consequences

- **Good:** one skill behaves the same on each family that the routing table selects. Each skill has a measure, so a regression in its deliverables shows in its eval report. The rule loads for each agent through the guidance registry.
- **Good:** the deterministic steps stay in code, which the top rules of the repository require.
- **Bad:** each new skill costs an eval set and a verification section.
- **Bad:** the runner `evolve skills eval` and the new check of `evolve skills check` are new code. Until they land, the rule holds through review, and the convention lists the manual check.
- **Bad:** the 37 skills that came before this ADR stay on the legacy list until each gets its eval set.

## Rejected

- **`claude plugin eval` as the runner.** It runs only in Claude Code, so it cannot measure a skill on the other families.
- **A copy of each skill for each CLI.** ADR-0040 keeps one source and generated projections. Copies drift.
- **Evals in prose only.** A prose eval measures nothing, and ADR-0172 requires a check that a command runs.
- **An eval set only for new skills, with no legacy list.** The old skills then never get a measure. A list that only becomes shorter moves each old skill to the rule.
