# ADR-0179: The loop is judged by an eval that measures each change at the layer where it acts

- **Status:** Proposed (2026-12-02).
- **Plan:** [loop-eval-2026-12](../../plans/loop-eval-2026-12.md). **Research:** [loop-eval-design-2026-12](../../research/loop-eval-design-2026-12.md). **Design:** [loop-eval](../loop-eval.md).
- **Mandates:** the operator gave two mandates on 2026-12-02. [Spec section 0](../loop-eval.md#0-the-operator-mandates) maps each element of them to the design.
  - "Make sure all research reports and docs are all collected under docs folder, this is the mandatory requirement to store in a structured folder"
  - "Building the eval is your highest priority and use the research skill to formalize the design and plan by referencing others works"
- **Relates to:**
  - [ADR-0178](0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md): its layers, critical path, Track M verdict and ledger stay the one home. This record refines the verdict of a change that a policy key selects. The regression rule of its decision 18 stays.
  - [ADR-0153](0153-quality-is-a-panel-of-separate-indexes-with-intervals-that-the-signal-center-publishes.md): the eval reuses the panel indexes as its guardrails. Its replay harness gives PQ2, as decision 16 asks.
  - [ADR-0157](0157-the-loop-works-its-own-code-a-narrow-fence-and-held-proposals.md): the judge components join the protected surface with an existing class. A change to them is a held proposal.
  - [ADR-0167](0167-shadow-stages-prove-themselves-on-chained-evidence.md): a decision rule is scored in shadow first. From phase P4, an enforce flip cites a verdict.
  - [ADR-0152](0152-one-phase-agent-runs-from-the-command-line-with-no-cycle-through-the-phase-runner.md): each replay trial runs one phase through `evolve agent run`.
  - [ADR-0156](0156-the-cli-is-the-service-interface-and-the-pipeline-reads-no-ambient-control-flags.md) and [ADR-0177](0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md): the assignment reads no ambient control, and the gate is a local Go verb.
- **Evidence:**
  - A 20% effect needs 13 triage calls in each arm, and about 700 shipped cycles at the cycle layer (research F1.2).
  - A comparison before and after a boundary cannot say which change moved a series (P3.4).
  - Two whole waves in each arm never go below p = 0.33 (P3.8).
  - Self-optimizers removed their reward markers and sped up the clock of a scorer (P5.1, P5.2).
  - No metric reader of the loop is in the protected surface on 2026-12-02 (F1.16).

## Context

The loop changes itself each wave, and it writes the telemetry that judges it. In wave 194, one effect needed a sample 10 to 100 times larger at the cycle layer than at a phase call. So a whole-cycle number cannot judge one change, and a comparison across a boundary confounds the change with drift. The hard rules forbid a feature flag and a control value from the environment. The operator made the eval the highest priority, on research of the work of others.

## Decision

**Layered measurement.**

1. The eval judges each change at its acting layer, on the layers L0 to L4 of ADR-0178.
2. Whole-cycle and wave numbers are guardrails and monitors, pooled across waves. They are never the test.
3. Throughput is X = S·U/W. U is lane-hours over slot capacity, and W splits into its parts. [Spec section 3.3](../loop-eval.md#33-the-throughput-identity) is its one home.

**Attribution by randomized comparison, assigned by configuration data.**

4. Only a randomized comparison attributes a change. A comparison before and after a boundary never does.
5. Each experiment is a row of the `experiments` table in `.evolve/policy.json`.
6. An arm sets values of policy keys that exist. No feature flag and no environment variable select it.
7. A pure SHA-256 function of the experiment id and the unit id gives each arm.
8. Each run record and each `llm-calls` line carries its arms, configuration hash and harness version.
9. Several experiments share cycles as a factorial design. Two live experiments never set one key.

**Switchback blocks for shared resources.**

10. A class-B change uses switchback blocks of 2 to 4 hours, or a duet for a deterministic gate. The pool width follows the ramp of [throughput-t5c](../throughput-t5c.md) instead.
11. The first block after each switch is a buffer. The analysis leaves it out.

**A/A calibration first.**

12. An experiment makes no claim before a passed A/A of its layer and design at the current harness version.

**The four verdicts.**

13. One ordered rule gives the verdict: the calibration, then the attrition, then the statistic. [Spec section 7.4](../loop-eval.md#74-the-verdict-rule) is its one home.
14. The rule gives IMPROVED, NON_INFERIOR, INCONCLUSIVE or REGRESSED. IMPROVED needs a replication. REGRESSED rolls the change back.
15. The row fixes the plan of analysis before its first unit, with at most four looks.
16. The four verdicts refine the Track M verdict of ADR-0178. They do not replace its regression rule.

**The replay harness with a sealed holdout.**

17. A replay harness runs frozen tasks from landed items, with five admission checks and history cut at the base.
18. A time-split holdout is sealed from scout, retro and the learning stores.

**The judge components that the loop cannot edit.**

19. The readers, the assignment, the verdict code, the tasks, the holdout, the graders and the baselines are protected.
20. A change to a judge component is a held proposal. It starts a new harness version and new baselines.
21. No metric that a cycle changed scores that cycle.
22. A monitor can block a change. Its score never enters the fitness signal.
23. From phase P4, each enforce flip cites a ledger row with IMPROVED or NON_INFERIOR.

**The operator mandates.**

24. Each research report has an STE dossier and a verbatim copy under `docs/research/sources/`.
25. The STE lint leaves out only the source folders under `docs/research/sources/`. The operator approved this gate change.
26. The eval is the head feature. Its phase P0 comes before other feature work.
27. Each design rule of the eval cites the work of others, through the research skill.

## Consequences

- **Good:** a change that acts on a triage call gets a verdict in one wave, not in about 88 waves (F1.2).
- **Good:** concurrent arms share the host and the API, so the drift of a wave becomes balanced noise (P3.5).
- **Good:** many changes can share one wave, because each experiment is a randomized A/B.
- **Good:** the loop cannot change the code or the data that judge it without an operator approval.
- **Bad:** 20 slices in five phases over about ten waves. The verdict code and the replay harness are new code.
- **Bad:** a build replay comparison costs about 60 lane-hours (P4.11). It runs only in idle slots.
- **Bad:** a change of a reader becomes a held proposal, and it costs one operator approval.
- **Risk:** within-wave arms share the host, so a change that saves CPU also helps its control arm. The load covariate and the switchback reduce this bias.

We revisit decision 10 if the switchback A/A shows a carryover longer than one block. We revisit decision 3 if the operator chooses the slot-hour form of U of the 10x plan. [Spec section 3.3](../loop-eval.md#33-the-throughput-identity) gives both values for wave 194.

## Rejected

- **Waves before and after only.** Each arm is one cluster, so the comparison cannot attribute a change (P3.4).
- **An offline benchmark only.** It gives no real loop data, which M7 asks for, and public suites are broken in part (P4.1, P4.2).
- **A runtime flag for each change.** Two hard rules forbid a feature flag and an environment control (F1.17).
- **A hosted eval platform.** The hosted Evals API of OpenAI shut down on 30 November 2026 (P7.3), and ADR-0177 keeps GitHub to releases.
- **Whole waves as switchback blocks.** Two waves in each arm never go below p = 0.33 (P3.8).

The plan scores five designs: [plan section 4](../../plans/loop-eval-2026-12.md#4-candidate-designs).
