# ADR-0175: Every issue goes through one deterministic evidence process, and its record matches the true history

- **Status:** Accepted (2026-11-30, the operator asked that the rule be recorded and obeyed). The checks of decisions 3, 11 to 21 and 22 are planned; until they land, the console runs the procedure by hand.
- **Plan:** [incident-retrospective-2026-11.md](../../plans/incident-retrospective-2026-11.md). **Research:** [incident-retrospective-2026-11.md](../../research/incident-retrospective-2026-11.md). **Skills:** [issue-record](../../../skills/issue-record/SKILL.md), [issue-analyze](../../../skills/issue-analyze/SKILL.md), [issue-retro](../../../skills/issue-retro/SKILL.md).
- **Relates to:**
  - [ADR-0132](0132-documents-are-written-through-one-skill.md): each record is written through `docs-write`.
  - [ADR-0172](0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md): a record is a deliverable, so it gets a static check (`evolve issue check`) and an authentic check (the intervention proof).
  - [ADR-0174](0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md): the incident skills follow the portability and eval rules.
  - The plan [incident-knowledge-base-2026-11.md](../../plans/incident-knowledge-base-2026-11.md): this ADR adds rules to its record, bundle and verbs.
- **Evidence:**
  - The operator, 2026-11-30: "I want to make sure all issues are going through the same static investigation and recovery process that recording all the traces and logs that justify and support our logics to fix the issue, it has to 100% reflect to the true and history". Then: "Write this in to specific policy or adr to make sure it's recorded and obeyed".
  - Wave 194: the record of the host-cache test ([PR #1929](https://github.com/mickeyyaya/evolve-loop/pull/1929)) shipped with no evidence bundle, no index row and times marked "about". The record of the gc check test cites 12 evidence sources by sha256, with exact UTC times.
  - The evidence store lost content. Over its byte budget, `evictOverBudget` deletes a copy and keeps only its source path and sha256 (`go/internal/incidentbundle/bundle.go`). No caller writes the evidence archive (`go/internal/evidencex/archive.go`).
  - Some logs flow only "from that point in time forward", so evidence that is not captured when the issue occurs is lost (research P2.6). CAST and the A3 check require proof that a fix was effective (research P5.6).
  - On Who&When, an LLM finds the step that caused a failure in 14.2% of cases (research P6.7). An LLM cause thus needs an intervention to confirm it.

## Context

The repository has the skills `issue-record` and `issue-analyze`, and the verbs `evolve issue evidence add`, `check`, `render` and `list`. Nothing makes each issue use them, and nothing checks that a record cites evidence that exists. In wave 194 a record shipped with approximate times and no bundle, and the evidence store dropped content that it reported as kept. A record that a person or an LLM writes from memory does not match the true history.

## Decision

1. Each issue, alert or mistake follows one procedure: capture, analyze, fix, record, check, index, verify.
2. Code captures the evidence before any fix, through `evolve issue evidence add` with a sha256 manifest.
3. The capture keeps the content of each source. A pointer entry is valid only when an archive keeps its content.
4. Each timeline row gives an exact UTC time from a file or a signal, and cites one evidence id.
5. An observation that was not captured is marked as not captured. It is never given as evidence.
6. A record keeps each failed try and the reason that it failed.
7. A cause is confirmed only with an intervention proof, and the record keeps the hash of the proof output.
8. For a code cause, the proof is a test: red before the fix, green after it, red on revert.
9. For an environment cause, the proof is a controlled rerun that changes one named factor.
10. A cause without a proof is a hypothesis or is inconclusive.
11. Four triggers start a wave retrospective through `issue-retro`. Code computes each trigger.
12. Trigger `brake`: the wave engaged the brake.
13. Trigger `repeat`: one mechanism class is in two or more records of one wave.
14. Trigger `share`: one mechanism class is in 20% or more of the cycles of one wave.
15. Trigger `operator`: the operator asks for a retrospective.
16. After a brake, the next wave starts only when three conditions are true.
17. Containment: the check-in step that caused the brake reads OK in a new check-in.
18. Countermeasure: the fix has merged, and its proof (decision 8 or 9) passed on main.
19. Monitor: a recurrence monitor for the mechanism class runs.
20. `evolve issue check` refuses a record whose cited evidence id, test, PR or commit does not resolve.
21. The commit gate and CI run `evolve issue check` on each changed record.
22. A lesson is promoted only as a guard, a gate or a test, with its record id and evidence hash.
23. This ADR is the one home of the triggers, the restart conditions and the proof rules. Other files cite the decision number.
24. The numbers of decisions 13 and 14 are the first values of planned policy keys (plan D29 and D30).
25. The restart gate of decisions 16 to 19 runs at shadow first, then at enforce.
26. Only the operator overrides the restart gate, and the override records its reason.

## Consequences

- **Good:** each record can be checked against its evidence by a command, so the record matches the history or the check fails.
- **Good:** a fix that does not work shows in the effectiveness check, not in a later incident.
- **Bad:** each issue costs the capture and the check, also for a small mistake. A small mistake still gets one session-log row, as `issue-record` states.
- **Bad:** decisions 3, 11 to 21 and 22 need new code. Until it lands, the console keeps each pointer source by sha256 in the hub backup store, and runs `evolve issue check` by hand.
- **Bad:** decisions 16 to 19 can hold a wave longer than "the fix merged". The research shows that a merged fix that does not work starts the next incident.

## Rejected

- **A narrative record without evidence ids.** A narrative from memory can drift from the history, and no command can check it.
- **An LLM retrospective with no code checks.** The measured accuracy of LLM root-cause analysis is low (research §6), and nothing then catches a wrong cause.
- **A restart on "the fix merged".** Toyota, the Google error budget policy and Cloudflare restart only when the outcome is back or the countermeasure is in place (research P4.1 to P4.3).
- **Records only for issues above a severity level.** A small mistake that recurs is the signal of a class. The session log keeps its frequency.
