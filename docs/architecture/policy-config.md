# User Policy Configuration (`.evolve/policy.json`)

The **policy** layer is the user-controlled rule set that bounds the autonomous
pipeline. It is the *top authority*. It constrains what the routing advisor is allowed to
do and pins how individual phases dispatch. It ranks above the per-agent profile defaults
and even above operator env overrides.

It lives in a single user-owned, version-controllable file: `.evolve/policy.json`.
The file is **optional** — absent means "no user rules" (the advisor and the
dispatch resolver use their built-in defaults). A present-but-malformed file is
a hard error (a typo'd rule fails loudly rather than silently disabling the
policy).

The whole file decodes strictly (X18a, [llm-isolation.md](llm-isolation.md) §27).
A key that is not in the schema below fails the load, at any level. The
error names the file, the full key path and the fix, for example
`policy: parse .evolve/policy.json: unknown policy key "fleet.cuont": remove it or check its spelling`.
Three top-level metadata keys are allowed and have no effect: `$schema`,
`description` and `version`. The same words below the top level are unknown keys.

To fix a refused file, read the key path in the error. Then correct its
spelling against the schema below, or remove the key. An older release
ignored such a key, so the key had no effect before.

Each `stage` key obeys the rules of [shadow-stage-contract](shadow-stage-contract.md) before it flips to `enforce`.

The loop refuses to start on a refused file, because the `cli-routing` preflight
check halts. A best-effort reader that runs mid-wave prints one
`[policy] WARN` line (`policy.LoadOrDefaults`). It then uses the compiled
defaults, but each safety floor fails closed to `enforce`: `docs_floor.stage`,
`docs_floor.ste_stage`, `comment_floor.stage` and `cover_changed.stage`.

## Schema

```jsonc
{
  // Phases the routing advisor may NEVER drop from a cycle. Merged into the
  // orchestrator's mandatory set. (The non-configurable integrity floor —
  // ship ⇒ build ∧ audit — always applies on top, regardless of this list.)
  "mandatory_phases": ["scout", "build", "audit", "ship"],

  // Hard per-phase dispatch pins, keyed by PHASE name. Each pin may set "cli",
  // "model", or both. An empty field means "no pin for that dimension".
  "pins": {
    "audit": { "cli": "claude-tmux", "model": "claude-opus-4-8" }
  },

  // Context-fill telemetry: warn when a launch's prompt-side tokens occupy more
  // than this percentage of its driver family's effective context window.
  // Absent / empty / out-of-range (<=0 or >100) ⇒ 60.
  "context_fill": { "warn_threshold_pct": 60 },

  // KB recall bound + failure-lesson novelty gate. Absent / empty /
  // out-of-range ⇒ recall_k=5 (today's compiled bound), novelty_threshold=0.9.
  "research": { "recall_k": 5, "novelty_threshold": 0.9 },

  // The ACS predicate lane (`evolve acs suite`, the audit). go_timeout_s is ONE
  // budget shared by every scope (absent / 0 ⇒ 60 s). predicate_env names the
  // operator-owned EVOLVE_ keys the suite copies from its environment into every
  // predicate's, past the scrub that drops the rest of the namespace. A lane
  // protocol key (ipcenv.ProtocolKeys) or a suite export (EVOLVE_PROJECT_ROOT,
  // the worktree-root key, CHANGED_PACKAGES) is refused with a warning in the
  // verdict; every other entry still forwards (ADR-0114).
  "acs": { "go_timeout_s": 600, "predicate_env": ["EVOLVE_FLAG_CAMPAIGN"] },

  // The inbox priority rank (ADR-0121). Decoded STRICTLY: an unknown key or an
  // invalid value fails the load. Absent ⇒ the compiled default shown here.
  "inbox_priority": {
    "class_order": ["correctness", "stability", "performance", "debuggability",
                    "feature", "maintainability", "hygiene", "security"],
    "factors": { "base": 0.45, "class": 0.2, "unblocks": 0.15,
                 "recurrence": 0.1, "age": 0.05, "goal": 0.05 },
    "age_halflife_days": 30,
    "unblocks_cap": 3,
    "recurrence_cap": 5,
    "active_campaigns": [],
    "preempt_margin": 0.05
  },

  // The inbox curator (inbox-curator.md). Decoded STRICTLY. Absent => the
  // compiled default shown here: the shadow stage and the default kinds.
  "inbox": {
    "curator": {
      "stage": "shadow",
      "overlap_refuse": 0.5,
      "overlap_warn": 0.3,
      "consume_min_share": 0.5,
      "kinds": ["bug", "docs", "feature", "fix", "hardening", "maintenance",
                "pipeline-integrity", "pipeline-repair", "refactor", "research",
                "security", "sweep", "task", "techdebt", "test"]
    }
  },

  // The convergence policy (ADR-0126). The convergence sub-block decodes
  // STRICTLY: an unknown key or an out-of-range number fails the load; an
  // unknown stage or bar word warns and resolves to its default. Absent ⇒ the
  // compiled default shown here. An unknown key in any block fails the load.
  "workflow": {
    "convergence": {
      "stage": "shadow",
      "max_fix_rounds": 3,
      "base_blocking_bar": "MEDIUM",
      "raised_blocking_bar": "HIGH",
      "concentration_threshold": 0.6,
      "concentration_window": 2,
      "concentration_min_findings": 5,
      "max_backward_edges": 3
    },
    // The retry ladder (ADR-0142). An unknown stage, or a budget that is
    // not 0 and is outside 64 to 16000, fails the load.
    "retry_ladder": {
      "stage": "shadow",
      "digest_tokens": 2000,
      "audit_fix": { "max_files": 3, "max_lines": 40, "max_code_lines": 10,
                     "max_tokens": 6000, "no_new_production_logic": true }
    }
  }
}
```

## Routing and run knobs (X18c)

These keys replace the class (b) environment names of [control-flags.md](control-flags.md#classes-of-the-readers-outside-the-registry) (X18c, ADR-0156 I-16). The pipeline reads them at each cycle start. An absent key keeps the value of the phase registry or the compiled default. When a former name is set in the environment, the cycle start prints one `[policy] WARN` that names the key below.

```jsonc
{
  "router": {
    "dynamic_routing": "advisory",
    "routing_mode": "llm",
    "conditional_mandatory": { "plan-review": "cycle_size==large" },
    "max_optional_insertions": 4
  },
  "gates": { "phase_io": "enforce" },
  "cli_health": { "enabled": true },
  "bridge": { "max_concurrent": { "claude-tmux": 2 } },
  "workflow": { "intent_delta": false }
}
```

| Key | Values | Effect | Former name |
|---|---|---|---|
| `router.dynamic_routing` | `off`, `shadow`, `advisory`, `enforce` | The rollout stage of the routing advisor. An unknown word gives `off` and a warning. | `EVOLVE_DYNAMIC_ROUTING` |
| `router.routing_mode` | `llm`, `static` (and their aliases) | The routing brain. An unknown word gives `llm` and a warning. | `EVOLVE_ROUTING_MODE` |
| `router.conditional_mandatory` | a map of phase to `field op value`, joined with `&&` | It adds or replaces a conditional spine rule of the phase registry. A rule for `tdd` replaces the whole registry rule. | `EVOLVE_CONDITIONAL_MANDATORY` |
| `router.max_optional_insertions` | an integer, `0` allowed | The cap on the optional phases that the router inserts. | `EVOLVE_MAX_OPTIONAL_INSERTIONS` |
| `gates.phase_io` | `off`, `shadow`, `advisory`, `enforce` | The stage of the typed phase I/O (ADR-0050). | `EVOLVE_PHASE_IO` |
| `cli_health.enabled` | `true`, `false` (absent means `true`) | `false` turns off the bench layer: the bench writer, the demotion, the canary and the usage probe. | `EVOLVE_CLI_HEALTH` |
| `bridge.max_concurrent` | a map of driver to an integer | The cap on the sessions of one driver at a time. Absent or `0` means no cap. | `EVOLVE_CLI_MAX_CONCURRENT_<FAM>` |
| `workflow.intent_delta` | `true`, `false` | `true` runs the intent phase in delta mode. | `EVOLVE_INTENT_DELTA` |

`router.ApplyPolicy` is the one projection of these keys. The cycle, `router.PolicyForProject`, `evolve phase verify` and the dashboard all read through it. `EVOLVE_COMMIT_EVIDENCE` got no key, because no code consumed its stage.

The other class (b) names have a home that is not a key here. `mandatory_phases` and `pins` are in the schema above. `evolve loop --cli <agent>=<driver>` and `--model <agent>=<tier>` set a per-run override, and `evolve worktree --lane` sets the lane. The agent profile holds `system_prompt` and `permission_mode`.

## Sandbox mode and credential opt-ins (X18d)

These keys replace class (c) environment names of [control-flags.md](control-flags.md#classes-of-the-readers-outside-the-registry) (X18d, ADR-0156 I-16).

```jsonc
{
  "sandbox": { "mode": "on" },
  "bridge": { "allow_anthropic_base_url": true, "allow_openai_api_key": true }
}
```

| Key | Values | Effect | Former name |
|---|---|---|---|
| `sandbox.mode` | `auto` (the default), `on` | `on` prints a WARN when the inner sandbox cannot apply. The parse refuses `off` and each other word. | `EVOLVE_SANDBOX` |
| `bridge.allow_anthropic_base_url` | `true`, `false` | `true` passes `ANTHROPIC_BASE_URL` to each LLM cell. Without the key, the Claude drivers refuse to start when it is set. | `BRIDGE_ALLOW_ANTHROPIC_BASE_URL` |
| `bridge.allow_openai_api_key` | `true`, `false` | `true` passes `OPENAI_API_KEY` to each LLM cell. Without the key, the codex drivers refuse to start when it is set. | `BRIDGE_ALLOW_OPENAI_API_KEY` |

At each start of the bridge adapter of a cycle, each credential opt-in that is on emits one `CONTROL_BYPASS_USED` signal with the actor `policy.json`. The signal does not depend on the stage `isolation.i2.stage`.

A policy key cannot turn the sandbox off. The operator turns it off for one run with `evolve loop --sandbox-off=<reason>` or `evolve cycle run --sandbox-off=<reason>`. The run writes one `control_bypass` ledger entry and one `CONTROL_BYPASS_USED` signal, and a launch inside an LLM cell refuses the parameter.

## KB recall and lesson novelty (`research`)

Two knobs over the lessons corpus (`.evolve/instincts/lessons`), both resolved by
`policy.Policy.ResearchConfig()` (`go/internal/policy/research_config.go`).

| Key | Range | Default | Effect |
|---|---|---|---|
| `recall_k` | 1–50 | **5** | How many lessons one KB lookup returns — the top-k **prefix** of the existing deterministic ranking, not a resample. Resolved at the composition root (`go/cmd/evolve/cmd_cycle.go`, `kbRecallK` → `research.NewFileKBWithRecall`) and consumed by the advisor's recall memory (`Orchestrator.recallForPlan`). |
| `novelty_threshold` | (0, 1] | **0.9** | Similarity at or above which an incoming deterministic failure lesson counts as a near-duplicate of one already on disk and is skipped (`faillearn.WithNoveltyThreshold` → `go/internal/faillearn/novelty.go`). |

Out-of-range values fall back to the built-in.
`recall_k: 0` silently disables advisor recall memory if the loader accepts it. `novelty_threshold: 0` suppresses
every lesson write if the loader accepts it. An operator cannot express either intent by accident.

**The recall default is held at 5 on purpose.** It is the value that the compiled
`research.maxResults` has always carried, so the new knob changes no
install's behaviour. A lower value narrows the failure recall of the advisor. That is a
phase-integrity regression, not a token optimisation.

### Why the novelty gate sits in the writer

A lesson id is `cycle-N-<scope>-<slug>`. So the same observation that recurs on a later
cycle lands under a *different* filename. The exact-path dedupe of `writeIfAbsent` cannot
see it. A corpus that repeats one failure for twenty cycles crowds recall with
twenty copies of it.

The gate therefore intercepts `faillearn.WriteArtifacts` itself
(the one Go lesson-write seam, reached from `cmd_loop_outcome.go`,
`core/failure_learning.go` and `core/reset.go`). It does not live in a helper that the
write path never calls.

Similarity is Jaccard overlap over the *observation-bearing* fields only —
`pattern`, `description`, `defects` and `failureContext`. `id`, `source` and
`preventiveAction` all embed the cycle number. If the gate included them, every
recurrence looks novel and the gate never fires. Pure-digit tokens are dropped for
the same reason. Two hard rules bound the gate, both pinned by tests:

- a materially different failure is **never** suppressed (suppressing evidence is
  irreversible, so anything short of an almost token-identical match is written);
- corpus rot is **inert** — an unparseable neighbour is skipped, never treated as a
  reason to drop the incoming lesson, and never rewritten or deleted.

A suppressed lesson is not an error, and the failing cycle's own
`retrospective-report.md` is written either way.

## Inbox priority rank (`inbox_priority`)

The block configures `internal/inboxrank`, the one computed order over pending inbox items ([ADR-0121](adr/0121-inbox-priority-is-a-computed-rank.md); `evolve inbox rank` shows it). An item's score is `Σ factor × feature`, each feature in [0, 1].

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `class_order` | the `priority_class` values, most urgent first; a class at position `i` of `n` scores `(n − i) / n`, one the order lacks scores 0. `evolve inbox add` refuses an item whose class it does not name. | correctness > stability > performance > debuggability > feature > maintainability > hygiene > security (operator correction, 2026-10-06) | empty, a blank or padded entry, a duplicate |
| `factors` | the weight of each feature: `base` (the item's weight), `class`, `unblocks`, `recurrence`, `age`, `goal`. A present block must name all six; 0 turns one off. | 0.45, 0.20, 0.15, 0.10, 0.05, 0.05 | a missing or unknown factor, a negative weight, all six 0 |
| `age_halflife_days` | the days after filing at which the age feature reaches 0.5 | 30 | 0 or less |
| `unblocks_cap` | the dependent count at which the unblocks feature saturates at 1 | 3 | below 1 |
| `recurrence_cap` | the recurrence count at which the recurrence feature saturates at 1 | 5 | below 1 |
| `active_campaigns` | the `campaign` values whose items get the goal feature | none | a blank, padded or duplicated entry |
| `preempt_margin` | the score margin by which a new item must beat the lowest uncommitted planned slot to take it at a wave boundary. (Read from the plan's P4; unused in P1.) | 0.05 | negative |

The checked-in file names the class order and the factors explicitly, so the operator's weights live in config rather than in the compiled default. Since the plan's P2 (2026-10-06) the block orders the work of the loop. These consumers all read the rank that the block configures (loaded per evolve dir by `internal/inboxrank/rankinputs`):

- the wave seed;
- the widen;
- the launch refill;
- the `inbox_batches` menu of the triage prompt;
- `evolve inbox batches`;
- the queue of the dashboard.

The block also decides what `evolve inbox rank` shows and which classes `evolve inbox add` accepts. A malformed block makes those consumers rank with the compiled default and warn. `evolve inbox rank` and `evolve inbox add` refuse it. (Under P1, from the same morning, the block changed only the output of the verb and the classes that `add` accepts.)

## Inbox curator (`inbox.curator`)

The block configures `internal/inboxcurator`, the deterministic checks of the inbox ([inbox-curator.md](inbox-curator.md); plan P3 in [the inbox prioritization plan](../plans/inbox-prioritization-2026-10.md)). `evolve inbox add` reads the thresholds and the kinds.

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `stage` | `shadow` publishes the proposals of the curator only. `enforce` also applies each proposal whose deterministic check passes. The stage does not govern `evolve inbox add`: its intake always refuses. | `shadow` | a value other than `shadow` or `enforce` |
| `overlap_refuse` | the similarity at or above which `evolve inbox add` refuses an item that shares a fix surface with an open item | 0.5 | 0 or less, or above 1 |
| `overlap_warn` | the similarity at or above which `evolve inbox add` warns about such an item | 0.3, or `overlap_refuse` when that is lower | below 0, or above `overlap_refuse` |
| `consume_min_share` | the share of the named tests of an item that must exist before the curator proposes to consume it | 0.5 | 0 or less, or above 1 |
| `kinds` | the `kind` values that `evolve inbox add` accepts | the 15 kinds above | empty, a blank or padded entry, a duplicate |

The similarity is the token Jaccard of the title and the acceptance of two items. The live inbox of 2026-10-27 had 2,710 pairs of open items with a shared fix surface. The highest similarity was 0.52, and 13 pairs were between 0.3 and 0.5. These numbers set the defaults.

### Inbox trailer check (`inbox.curator.trailer`)

`inbox.curator.trailer.stage` sets the stage of `evolve inbox trailer-check --range`. `shadow` (the default) prints violations and exits 0. `enforce` prints violations and exits 1. Any other value or unknown key fails `policy.Load`.

## Boundary ratchet record (`boundary.ratchet_merge`)

`boundary.ratchet_merge.stage` sets what the boundary step `ratchet-tighten` does with its pull request. The words are `off`, `shadow` and `enforce`. An absent key or an empty word means `shadow`.

- `off` records nothing and emits no signal.
- `shadow` reports `would record` and records nothing.
- `enforce` records the PR for the next integration batch.

Any other word or unknown key fails `policy.Load`. The field type is the named string type `RatchetMergeStage`. An unreadable policy file gives no record and the reason `policy_unreadable`.

## Live incident reaction (`healing.live_reaction`)

The block configures the live reaction of the incident detector ([internal-selfheal.md](packages/internal-selfheal.md#the-live-reaction)). Each cycle process runs it on a `cycle.sealed` event with the verdict FAIL. It opens an incident at once when a `pipeline-code` failure class fails for the third time ([failure-identity-lifecycle.md §4](failure-identity-lifecycle.md#4-failure-class-fingerprint)).

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `stage` | `off` arms nothing. `shadow` writes the incident record and emits the `selfheal.incident` event with the field `reaction` `would_brake`. `enforce` also engages the loop brake `.evolve/loop-stop` once, so the rolling pool admits no new lane. | `shadow` | a value other than `off`, `shadow` or `enforce` |

## Repair cycle (`healing.repair_cycle`)

The block configures the filing of repair items by `evolve selfheal propose` ([llm-isolation.md §20.5](llm-isolation.md#205-as-built-x16-shadow)).

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `stage` | `off` files no item. `shadow` files each accepted `open-repair-item` proposal as a console-routed item and emits `HEALING_REPAIR_ROUTED`. | `shadow` | `enforce` (until the item `selfheal-repair-t1-lane-route` ships) and any value other than `off` or `shadow` |

## Convergence policy (`workflow.convergence`)

The block configures `internal/convergence`, the one rule every repeat-until-accepted loop uses to choose its next rung ([ADR-0126](adr/0126-every-iterative-loop-converges-or-escalates.md), [design](convergence-policy.md) §8; `evolve convergence decide` prints a decision). Absent means the compiled defaults below.

| Key | Meaning | Default | Refused or warned |
|---|---|---|---|
| `stage` | `shadow`: loops compute and signal the decision; `enforce`: loops act on it. The console follows the decision from the start. | `shadow` | an unknown word warns and resolves to `shadow` |
| `max_fix_rounds` | *N*: rung 1 for rounds 2 … *N*−1, rung 2 for the final round *N*, rung 3 after it; never a round *N*+1. A loop with its own budget (the audit-repair envelope, `TaskRetryCeiling`, `maxRecoveryDepth`) passes that instead. | 3 | below 1 fails the load |
| `base_blocking_bar` | the severity at or above which an OPEN finding blocks until the final round | `MEDIUM` | a word other than CRITICAL, HIGH or MEDIUM warns and resolves to `MEDIUM` |
| `raised_blocking_bar` | the bar from the final round on, for the loops that raise it (code-review, console lanes, the cycle) | `HIGH` | an unknown word warns and resolves to `HIGH`; a bar below the base warns and is held at the base |
| `concentration_threshold` | the share of a window's findings in one component that, on two consecutive windows, escalates that component | 0.6 | at or below 0, or above 1, fails the load |
| `concentration_window` | the judgments one concentration window spans | 2 | below 1 fails the load |
| `concentration_min_findings` | the findings (LOW or above) a window needs before its share is defined | 5 | below 1 fails the load |
| `max_backward_edges` | the cycle loop's *N*: the backward edges (audit → build, retro → tdd, ship → ship, …) one cycle may take before it stops with a continuation (design §6.1) | 3 | below 1 fails the load |

## Repair fixability (`workflow.repair.fixability`)

The block sets the stage of lane fixability classification ([ADR-0158](adr/0158-a-repair-round-runs-only-for-a-finding-the-lane-can-fix-and-the-auditor-applies-a-small-prescribed-fix.md), [internal-fixability](packages/internal-fixability.md)). One stage serves two checks: the check before a repair round, and the console companion check of the lane menu. The loader refuses a bad stage value with an error. `policy.FixabilityFor` holds `shadow` with a WARN when the policy file is refused.

| Key | Meaning | Default |
|---|---|---|
| `stage` | `off` disables classification. `shadow` records `REPAIR_HANDOFF` with `decision: would_stop`, and the repair round runs. A lane item with a console companion stays ready. `enforce` seals the cycle `handed-off` on a blocking handoff finding, with no repair round. A lane item with a console companion waits with the reason `console_companion_pending`. | `shadow` |

## Retry ladder (`workflow.retry_ladder`)

The block sets the stage of the retry ladder and the size of the digest of a raised try ([ADR-0142](adr/0142-a-capability-failure-climbs-one-bounded-retry-ladder.md), [design](retry-ladder.md) §5 and §7). The loader refuses a bad value, and the load of the whole file fails.

| Key | Meaning | Default |
|---|---|---|
| `stage` | `shadow`: each retry path asks the decider, records `LADDER_DECISION` and dispatches as before. `enforce`: the choice of the decider runs. The checked-in policy sets `shadow`. | `shadow` |
| `digest_tokens` | the token budget of the digest of a raised try, from 64 to 16000. 0 means the default. | 2000 |
| `audit_fix.stage` | the stage of the `audit_fix` rung, apart from `stage`. `off` declines the rung. `shadow` records the choice, and the handler writes its record and changes no file. `enforce` runs the handler. Another word fails the load. | `shadow` |
| `audit_fix.max_files` | the most files that an `audit_fix` estimate can touch, from 0 to 50. 0 means the default. | 3 |
| `audit_fix.max_lines` | the most estimated lines of an `audit_fix`, from 0 to 2000. 0 means the default. | 40 |
| `audit_fix.max_code_lines` | the most estimated lines of production code, from 0 to 2000. It applies when `no_new_production_logic` is true. | 10 |
| `audit_fix.max_tokens` | the most estimated tokens of an `audit_fix`, from 0 to 64000. 0 means the default. | 6000 |
| `audit_fix.no_new_production_logic` | true limits the production code lines of an `audit_fix` to `max_code_lines`. | true |

## Cycle spend (`workflow.cycle_spend`)

The block sets the spend limit of one cycle ([ADR-0158](adr/0158-a-repair-round-runs-only-for-a-finding-the-lane-can-fix-and-the-auditor-applies-a-small-prescribed-fix.md) decisions 14 to 16, [internal-cyclespend](packages/internal-cyclespend.md)). It is not `workflow.cycle_budget`, the stage of the loop end decision. The loader refuses three faults with the key name. They are an unknown stage, an unknown key and a value outside its range. The stages are `0`, `off`, `shadow` and `enforce`. To get the default, leave the key out.

| Key | Range | Meaning | Default |
|---|---|---|---|
| `stage` | `0`, `off`, `shadow`, `enforce` | `shadow`: the first boundary over the limit records `CYCLE_SPEND_LIMIT` with `decision: over`. The first failed audit with a legal edge to retro records `decision: would_stop` with the spend, and the flow of today runs. `enforce`: the first boundary over the limit that is not a stop point records `over`. The cycle stops at the first failed phase that has a legal edge to retro (a failed audit), records `stop` and seals `handed-off`. A passing audit still ships. | `shadow` |
| `max_llm_minutes` | 10 to 600 | the LLM minutes of the cycle | 90 |
| `max_fresh_tokens` | 100000 to 20000000 | input, output and cache-write tokens | 2500000 |
| `max_cache_read_tokens` | 1000000 to 500000000 | cache-read tokens | 40000000 |
| `max_audit_rounds` | 1 to 4 | `audit_dispatches` of the cycle | 2 |

## Item gate (`workflow.item_gate`)

The block sets the two rules that triage applies to each committed card ([throughput-t4b](throughput-t4b.md), [internal-itemgate](packages/internal-itemgate.md), [internal-itemgatereview](packages/internal-itemgatereview.md)). The spec rule needs acceptance lines, files and an interface. The size rule needs no more declared files than the cap. Each rule has its own stage key, so each rule flips on its own evidence.

The loader refuses an unknown stage word, a value outside its range and `enforce`, with the key name. Slice 1 has no send-back actor, so `enforce` stays refused until slice 3. To get the default, leave the key out.

| Key | Range | Meaning | Default |
|---|---|---|---|
| `spec.stage` | `off`, `shadow` | `shadow`: the reviewer records `TRIAGE_SPEC_GATE` for each committed card and changes nothing. `off`: no record. | `shadow` |
| `size.stage` | `off`, `shadow` | `shadow`: the reviewer records `TRIAGE_SIZE_GATE` for each committed card and changes nothing. `off`: no record. | `shadow` |
| `size.max_files` | 1 to 20 | the most declared files that a card can have | 5 (`itemgate.DefaultMaxFiles`) |

The default of `size.max_files` is a constant of the decider package. A change of the default therefore changes the decision version of the stage key. A value that `policy.json` sets also changes the version, because `workflow.item_gate.size` is the policy subtree of the size key.

## Blocker attribution (`workflow.blocker_attribution`)

The block sets when a shipped cycle names `waiting` as its blocker ([slow-cycle-blocker-attribution-2026-11](../plans/slow-cycle-blocker-attribution-2026-11.md), [internal-cycleblocker](packages/internal-cycleblocker.md)). The loader refuses an unknown key and a value outside its range with the key name. To get the default, leave the key out.

| Key | Range | Meaning | Default |
|---|---|---|---|
| `wait_share_pct` | 20 to 95 | the share of the wall time that is neither LLM time nor host time, at which `evolve wave status` names `waiting` | 50 |

## Builder self-check (`workflow.builder_selfcheck`)

The block sets the stage of the build handoff floor before the build session closes ([ADR-0158](adr/0158-a-repair-round-runs-only-for-a-finding-the-lane-can-fix-and-the-auditor-applies-a-small-prescribed-fix.md) decision 18, [internal-core](packages/internal-core.md), [internal-bridge](packages/internal-bridge.md)). The loader refuses an unknown stage and an unknown key with the key name. `off` and `0` turn the check off. To get the default, leave the key out.

| Key | Range | Meaning | Default |
|---|---|---|---|
| `stage` | `0`, `off`, `shadow`, `enforce` | `shadow`: the wait runs no floor. When the review gate rejects the build on the floor and the build has no GREEN self-check receipt for its tree, the orchestrator writes `builder-selfcheck-findings.json`. It records `BUILD_SELFCHECK_FINDINGS` with `source: gate` and `decision: would_return_in_session`. `enforce`: the bridge runs the floor before the close and sends the findings into the live session one time. The record says `delivered` or `delivery_failed`. | `shadow` |

## Supersede check (`workflow.supersede`)

The block sets the stage of the check that finds that the console took the item of a live cycle ([ADR-0158](adr/0158-a-repair-round-runs-only-for-a-finding-the-lane-can-fix-and-the-auditor-applies-a-small-prescribed-fix.md) decision 13, [internal-supersede](packages/internal-supersede.md)). The loader refuses an unknown stage and an unknown key with the key name. To get the default, leave the key out.

| Key | Range | Meaning | Default |
|---|---|---|---|
| `stage` | `0`, `off`, `shadow`, `enforce` | `off` and `0` turn the check off. `shadow` records a supersede. `enforce` stops the cycle: it runs no more phases. | `shadow` |

## Documentation floors (`docs_floor`)

The block sets the stages of the two documentation floors of the build handoff. The docs floor only WARNs. The STE floor fails the handoff at `ste_stage: enforce`. The loader decodes the block strictly. An unknown key, or a `stage` or `ste_stage` word that is not `0`, `off`, `shadow` or `enforce`, fails the load of the whole file. Thus a typo key in `docs_floor` stops every consumer of the policy, not only the two floors.

| Key | Meaning | Default |
|---|---|---|
| `stage` | the documentation floor for an architecture change without a document ([ADR-0077](adr/0077-docs-floor-for-architecture-changes.md)). `off` or `0` turns it off. `shadow` and `enforce` turn it on. | `enforce` |
| `ste_stage` | the STE lint of the changed documents ([internal-stelint](packages/internal-stelint.md), `evolve docs ste-lint`). `off` or `0` prints nothing. `shadow` prints the `[ste-lint] WARN:` line. `enforce` makes a finding on an added line a floor failure, which sends the document back to the build. The checked-in policy sets `enforce` (operator decision of 2026-10-21). | `shadow` |

## Changed-function coverage (`cover_changed`)

The block sets the stage of the changed-function coverage check of the build handoff ([plan](../plans/cover-changed-gate-2026-10.md), [internal-covchanged](packages/internal-covchanged.md)). The check runs the tests of the changed packages with coverage. Then it refuses each changed function below 100%. A test failure in that run refuses at `enforce`, and a plumbing fault only warns. A word that is not `off`, `shadow` or `enforce` turns the check off with a WARN.

| Key | Meaning | Default |
|---|---|---|
| `stage` | `off` skips the check. `shadow` prints the `[build-floor] WARN cover-changed (shadow)` line. `enforce` rejects the handoff. | `enforce` |
| `single_run` | `off` and `shadow` keep both test runs of a changed package. `enforce` skips the plain run of a package that the cover run held. A word that is not `off`, `shadow` or `enforce` fails the load. | `shadow` |

The key `single_run` is a stage key under [ADR-0167](adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md). It is a saving and not a safety floor. A refused policy file therefore leaves it at `shadow`. At `shadow`, the floor emits `BUILD_COVER_SINGLE_RUN_SHADOW` with the two verdicts of each covered package. The operator moves the key to `enforce` after a record with no disagreement. The design is section 10 of the [plan](../plans/cover-changed-gate-2026-10.md).

## Recovery retrospectives (`retrospectives`)

The block sets the stage of the retrospective documents that the cycle closeout writes ([spec](recovery-retrospective.md), [plan](../plans/recovery-retrospective-2026-10.md)). The loader decodes the block strictly. A word that is not `off`, `shadow` or `enforce` turns the writer off with a WARN. The writer is not a safety floor, so a refused policy does not move it to `enforce`.

| Key | Meaning | Default |
|---|---|---|
| `stage` | `off` writes no document. `shadow` writes the documents into the cycle workspace. `enforce` does the same until plan C4 to C6 add the publish and the todo retirement. The checked-in policy sets `enforce` (operator decision of 2026-10-27). | `shadow` |

## Continuation age (`continuation`)

The block sets how long a continuation binding lives (2026-10-27). `evolve gc` releases each binding older than `max_age_cycles` and removes its worktree ([cmd-evolve.md](packages/cmd-evolve.md)). The loader decodes the block strictly. An unknown key, or a value out of range, fails the load of the whole file, and the error names the key. When the file does not load, `evolve gc` skips the sweep with a WARN and releases nothing, because the age is then unknown.

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `max_age_cycles` | the number of cycles after which `evolve gc` releases a binding. The age is `lastCycleNumber` of `state.json` minus the cycle of the binding. | 100 | below 1, above 10000, or not a number |

Why: on 2026-10-27 the registry held 101 bindings, and 89 of them came from cycles before 1900 (the oldest from cycle 1127). Each kept its worktree out of `evolve worktree cleanup --stale`.

## Main source (`integration.main_source`)

The block selects the ref that the pipeline reads as "main", and the place where a landing ends ([ADR-0177](adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md), [local-first-integration](local-first-integration.md)). The loader decodes the block strictly. An unknown key, or a word that is not `github` or `local`, fails the read of the key, and the reader refuses to run.

| Key | Meaning | Default |
|---|---|---|
| `main_source` | `github` keeps the landing path of today: the train fetches `origin`, tests the batch on GitHub CI and pushes GitHub main. `local` lands on `refs/heads/main` of the hub store. The train fetches nothing, tests the batch on the local floor, and moves main with `merge --ff-only` in the worktree that holds it. At `local`, `evolve ship --class manual` commits and pushes nothing. Also at `local`, `evolve wave next` refuses to start until lanes support `local` (slice S3 of [the plan](../plans/local-first-integration-2026-12.md)). | `github` |

The operator sets `local` at a boundary, with no loop live. A reader asks the one key, so the key has no flag for each verb.

## Event channels (`events`)

The block sets the event channels ([event-channels.md](event-channels.md) section 2). The file lays its keys over `EventsDefaults()`, by channel name. A new name adds a channel. An unknown key, or a value out of range, fails the load of the whole file. A refused route does not. `evolve events channels` and `evolve gc` print one line for it.

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `segment_mb`, `lock_deadline_ms`, `queue_events`, `queue_bytes` | the size of a segment, the lock wait, and the Publisher queue limits | 16, 250, 1024, 4 MiB | below 1 |
| `enqueue_deadline_ms` | the wait for queue space; 0 never waits | 0 | below 0 |
| `channels.<name>.route` | a filter expression | the compiled route; empty for a new channel | a route that the grammar refuses (the load goes on) |
| `channels.<name>.qos` | `lossless` or `best_effort` | the compiled value; `best_effort` for a new channel | any other value |
| `channels.<name>.ttl_days` | the retention age | `gc.logs_ttl_days` | below 1 |
| `channels.<name>.max_total_mb` | the retention size cap | 128; 512 for `ledger` and `signals` | below 1 |
| `channels.<name>.segment_mb` | the size at which this segment rotates | the global `segment_mb` | below 1 |

## Wave health check (`wave.checkin`)

`evolve wave checkin` compares the records of the running wave with these numbers. The numbers are in `policy.WaveCheckinConfig`. The loader refuses an unknown key. A key that is 0 or less keeps its default.

| Key | Meaning | Default |
|---|---|---|
| `stall_min_age_minutes` | the wave age at which step A2 reads the ship count | 120 |
| `stall_min_live_lanes` | the live lanes at which step A2 reads the ship count | 4 |
| `min_ships_per_hour` | step A2 gives BRAKE (SLOW) under this ship rate, after the age and the lanes above | 0.25 |
| `abnormal_min_events` | step A4 gives BRAKE when one kind of WARN or ERROR event has this many events in the wave… | 15 |
| `abnormal_min_cycles` | …and this many cycles hold it | 3 |
| `stall_lines` | step A5 gives BRAKE when this many `LOOP_ORCH_LANE_STALLED` lines fall inside the window below | 3 |
| `stall_window_minutes` | the window of `stall_lines` | 60 |
| `load_per_core_limit` | step A8 gives BRAKE when every host sample of the last `load_sustained_minutes` is at or over this load for each core | 3.5 |
| `drought_minutes` | step A2 gives STALL when no lane ships for this long, and BRAKE at twice this long. A lane must be live or an item admissible | 90 |
| `window_minutes` | the window of the ship count in the reading of step A2 | 120 |
| `load_sustained_minutes` | the length of that window | 15 |

The check reads three more numbers and keeps no copy of them. Step A3 uses the breaker ceilings of `failure_policy.thresholds` (the same rules as the loop breaker). Step A8 uses `gc.disk_floor_gb` for the free disk. Step A5 reads the stall limit from the field `stall_minutes` of each signal.

Why: wave 185 shipped nothing for 5.7 hours, and the console read it as normal ([the plan](../plans/wave-checkin-verb-2026-11.md)). The defaults come from waves 184 and 185. Two waves are a small sample, so tune a number only with more waves.

## Free disk floor (`gc.disk_floor_gb`, `gc.disk_warn_gb`)

`evolve gc` states the free-disk floor on each run and warns before and after the floor is crossed (2026-11-14). It reads the free space of `os.TempDir()` and of the project root. A signal never replaces the sweep: the sweep runs in each case. The loader decodes both keys strictly.

| Key | Meaning | Default |
|---|---|---|
| `gc.disk_floor_gb` | whole GB of free disk. Under it, `evolve gc` writes a `WARN` line that names `gc.disk_floor_gb` to stderr. | 10 |
| `gc.disk_warn_gb` | whole GB of free disk. Under it and over the floor, `evolve gc` writes a `WARN` line that names `gc.disk_warn_gb`. A value under the floor counts as the floor. | twice the floor |

Why: test temp directories (`Test*`, `gittest*`) filled the host disk because no sweep matched them and a seat cleared shared temp by hand ([internal-gc.md](packages/internal-gc.md)).

## Expected signals (`expected_signal`)

The loop warns when a stage emits its start signal and its end signal does not follow. The design is in [signal-center-design.md](signal-center-design.md) section 8.1.

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `wave_seconds` | the limit between `wave.started` and `wave.ended` | 57600 | below 0, or not a number |
| `phase_seconds` | the limit between `phase.dispatched` and `phase.outcome` or `phase.aborted` | 5400 | below 0, or not a number |

A key that is 0 or absent keeps its default. The block refuses each other key.

## Experiments (`experiments`)

The key `experiments` is an array of rows. Each row is one experiment of the loop eval. The design is in [loop-eval.md](loop-eval.md#4-the-experiments-table). The check and the freeze are in [internal-policy.md](packages/internal-policy.md#the-experiments-table). The assignment is in [internal-experiment.md](packages/internal-experiment.md). A policy with no `experiments` key runs no experiment.

| Field | Meaning | Default | Refused |
|---|---|---|---|
| `id` | the name of the experiment | none | empty, or used twice |
| `class` | the class of the change | none | not `A` to `F` |
| `design` | `concurrent`, `duet`, `switchback`, `shadow` or `equivalence` | none | any other word |
| `unit` | `cycle`, `gate_run`, `landing` or `block` | none | any other word |
| `variants` | the arms: each has a `name` and a `policy` map of dotted policy keys to values | none | fewer than 2 arms, a repeated name, or a key that is not a registered policy key |
| `allocation` | the weight of each arm, in the order of `variants` | none | a duet with one; any other design with no weights, a negative weight, or a sum other than 100 |
| `primary`, `guardrails` | the primary metric and the guardrail metrics with their `delta_ni` | none | (frozen after the first unit) |
| `delta_min` | the smallest worthwhile effect | 0 | (frozen after the first unit) |
| `delta_ni` | the non-inferiority margin of the primary metric | the value of `delta_min` | (frozen after the first unit) |
| `max_n`, `looks` | the largest n of each arm, and the n at each look | none | more than 4 looks; both are frozen after the first unit |
| `strata`, `covariates`, `block_hours`, `buffer_blocks`, `warmup`, `attrition_tolerance`, `harness_version` | the other fields of the spec | none | none |

Two rows cannot set one policy key. A key that holds another key counts as the same key, for example `cover_changed` and `cover_changed.stage`. The key `experiments` is not a variant key. A field that is frozen cannot change after the first unit of the row. Removing the row does not free its id, because a registration ends only by an explicit end (slice P2d). Until the readers of a phase use the resolved policy, a cycle refuses a row with `unit` `cycle` (item `eval-p0b2-arm-values-reach-each-phase`).

## Token weights (`telemetry.token_weights`)

The token report adds the four token counts of a call with one weight for each count. The sum is the cache-weighted unit (CWU). The plan is [token-telemetry-2026-10.md](../plans/token-telemetry-2026-10.md), component T8.

A family is a subscription. It is the manifest `binary` of the driver of a row. The row `agy-claude-tmux` has the base driver `agy-tmux`, whose binary is `agy`, so it counts as `agy`. The report maps a row to its family through the bridge manifest. The policy does not map rows.

Two families exist: `claude` and `agy`. The families `codex` and `ollama` have no collector today, so they have no rows. A report that asks for a family without weights gets an error.

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `telemetry.token_weights.<family>.input` | the weight of an input token | 1 | below 0, or not a number |
| `telemetry.token_weights.<family>.output` | the weight of an output token | 5 | below 0, or not a number |
| `telemetry.token_weights.<family>.cache_read` | the weight of a cache read token | 0.1 | below 0, or not a number |
| `telemetry.token_weights.<family>.cache_write` | the weight of a cache write token | 1.25 | below 0, or not a number |

A key that is absent keeps its default. A weight of 0 is valid. The block refuses each other family and each other weight name with the error `unknown policy key`. The error of a negative weight names the full key, for example `telemetry.token_weights.claude.cache_read`. With two bad families, the error names the first in sorted order.

Why: the default weights are the plan figures (P3.22). A per-family quota fit can change them without a code change ([internal-policy.md](packages/internal-policy.md)).

## Disk pause limit (`preflight.disk_guard`)

The cycle start waits when free disk space is below 5%. This block sets how long it waits before it gives up.

| Key | Meaning | Default | Refused |
|---|---|---|---|
| `max_pause_s` | the longest wait, in seconds, before the cycle start stops with the signal `HOST_DISK_LOW` (outcome `gave_up`) | 1800 | 0, below 0, or not a number |

An absent key keeps its default. The block refuses each other key.

## Context-fill telemetry (`context_fill`)

The token telemetry of every launch carries a derived **fill reading**. It is the prompt-side
tokens that the resolver already recovered (`Input + CacheRead + CacheWrite`), divided by the effective context
window of the driver family, on a 0–100 scale. Generated
output does not sit in the prompt.

| Aspect | Behaviour |
|---|---|
| Effective window | claude family (`""`, `claude`, `claude-*`) → 200 000. Any family whose window has not been measured → 0. |
| Unmeasurable reading | An unconfigured window, or a launch no telemetry tier observed, yields the negative sentinel `tokenusage.FillPctUnmeasured` — never `0`, never `Inf`/`NaN`. "Unmeasured" and "0% full" must not read alike. |
| WARN | Emitted at the dispatch seam (`internal/bridge.Engine.recordTokenUsage`) **strictly above** the threshold, carrying the `CONTEXT-FILL` marker and naming the phase. The sentinel never warns. |
| Persistence | Each `llm-calls.ndjson` record carries `fill_pct`, so the reading is durable rather than only printed. |

The 200 000 claude window is deliberately conservative, below any advertised
maximum. The operationally useful signal is proximity to *degradation*,
not to the hard ceiling. Windows for unmeasured families are left at 0 on purpose.
A guess of one is not published, because it is a fabricated fill reading.

## Pin semantics (dispatch)

A pin is **absolute** — it overrides the entire normal resolution chain:

```
precedence (high → low):
  policy.pins[phase]          ← absolute (this file)
  EVOLVE_<AGENT>_CLI / _MODEL  (operator env)
  llm_config.json / profile    (defaults)
  built-in default
```

- `pin.cli` replaces the resolved primary CLI (dispatch log shows
  `source=policy.pin`). The profile's `cli_fallback` chain is still appended, so
  a pinned phase keeps CLI-failure resilience.
  - Since ADR-0104 (2026-09-14) every
    agent profile that names a `cli` MUST name a non-empty `cli_fallback`.
    `TestEveryAgentProfileHasAFallbackChain` guards the tracked tree. The five
    Claude-family-floor agents keep theirs in-family, `["claude-p"]`.
  - The
    universal tail (`workflow.universal_fallback`, the remaining available CLIs that the
    `allowed_clis` of the profile permits) is appended after it unconditionally.
  - A
    strict single-CLI phase is `allowed_clis: ["<family>"]` plus a single-driver
    chain, not an empty one.
- `pin.model` replaces the resolved model verbatim, bypassing the
  env/profile/default chain **and** the `"auto"` → model-catalog expansion (a
  pinned exact model never triggers a catalog lookup).

### Candidate-chain construction (single authority)

The CLI candidate chain behind both dispatch entry points is built by ONE
function — `buildCandidates(primary, prof, excludeProfileCLI)` in
`go/internal/llmroute/dispatch.go`. Common behaviour:

- The primary is first.
- Then `profile.cli_fallback` follows, whitespace-trimmed, with empties dropped. The first occurrence wins.
- The result always holds at least the primary (`Dispatch` fails loudly
  on an empty chain).

`excludeProfileCLI` is the only difference between the two callers. It is a
parameter, not a second copy of the loop (cycle-1265 collapsed the former
`candidatesFrom`/`chainCandidates` pair):

| Caller | `excludeProfileCLI` | Why |
|---|---|---|
| `llmroute.Resolve` | `false` | a pinned or env-forced primary keeps the profile's chain intact, so the phase retains CLI-failure resilience (see the `pin.cli` bullet above) |
| `llmroute.ChainFor` | `true` | `prof.CLI` names the CLI the composition root deliberately swapped away from (for example, the advisor routed around a benched family). If the chain re-appends it as a "fallback", the route walks straight back into it |

### Guardrails

A pin is validated against the phase profile's guardrails at dispatch:

- `pin.cli`'s family must be within the profile's `allowed_clis` (unless
  `allowed_clis` is empty or `["all"]`).
- `pin.model`'s tier (classified from the model identifier — for example
  `claude-opus-4-8` → deep) must sit within the profile's `model_tier_envelope`.

An out-of-guardrail pin **hard-fails the phase loudly** rather than silently
breaching the trust-kernel constraints. (Model-tier validation is best-effort
for model identifiers the tier classifier can't rank; this hardens once the
live model catalog provides authoritative model→tier mapping.)

### Escape hatch

`EVOLVE_POLICY_BYPASS=1` skips policy entirely for a run (pins ignored, normal
resolution applies). Routine use defeats the purpose of a guardrail — reserve it
for emergencies.

## Enforcement points

| Rule | Consulted by | Mechanism |
|---|---|---|
| `mandatory_phases` | routing advisor | merged into the orchestrator mandatory set; `ClampPlanToFloor` keeps them in every cycle plan |
| `pins[phase]` | dispatch resolver (`internal/llmroute`) | absolute CLI/model override, validated with `policy.ValidatePin` |
| `acs.predicate_env` | ACS suite (`internal/acssuite`: `forwardableKeys`, then `predicateEnv`) | each named key set in the suite's environment is copied into the environment of every predicate. Every other `EVOLVE_` key is stripped. Bounded in one place: a lane protocol key or one of the suite's own exports is refused and named in the `warnings` of the verdict. The refusal happens at projection, not at `policy.Load`, so one bad entry does not fail every policy consumer or drop the rest of the list. The suite reads the policy of the state root only, so a cycle worktree cannot widen it. The checked-in list is allowed to name only keys that a curated predicate reads |

Implementation: `go/internal/policy` (load + validate), consulted by
`go/internal/llmroute` (pin) and `go/internal/phases/runner` (load + bypass +
validate before dispatch).

`mandatory_phases` is applied uniformly with the shared `policy.MergeMandatory`
helper at **both** config-load sites: the composition root of the loop
(`cmd_cycle.go`) and the per-phase `router.PolicyForProject`. So even the self-skipping phases (triage,
tdd, build-planner) honor a policy-mandatory phase when they decide if to run.
