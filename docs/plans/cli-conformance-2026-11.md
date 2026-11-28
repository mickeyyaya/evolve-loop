# Plan: the move of `evolve` to the CLI design policy

- **Status:** proposed, 2026-11-29.
- **Policy:** [cli-design.md](../conventions/cli-design.md).
- **Research:** [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md).
- **Contract:** [cli-contract.md](../architecture/cli-contract.md).
- **Reference:** [evolve-commands.md](../reference/evolve-commands.md).

## Request

On 2026-11-24 the operator asked: "Search online on CLI interface design and write it down as the policy to obey."

Inbox item `cli-conformance-plan` turns that policy into five work components and files one inbox item per component.

## Facts

| Fact | Source |
|---|---|
| The registry holds 127 top-level verbs, and 45 verbs are absent from `evolve --help`. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.1 |
| 38 names hold a hyphen, and 17 names sit beside their own group. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.2 |
| Two help lists name build history instead of a noun or a task. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.3 |
| Code holds 11 `-json` literals, and top-level help holds 4 single-dash flags. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.4 |
| Three preview flags exist: `--dry-run`, `--dry-run=false`, and `--apply`. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.6 |
| `evolve`, `evolve nosuchverb`, and `evolve docs` break exit code 10 for usage faults. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.7 |
| 62 `coreVerbs` paths use an envelope out of 127 top-level verbs. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.8 |
| `subcommand` in `go/cmd/evolve/registry.go` has `Aliases` and no deprecation field. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.9 |
| 15 group names are plural, 61 summaries pass 80 characters, and three noun families split. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.11, F1.15, F1.16 |
| `cli-design.md` lists 15 deviation rows in section 11. | [cli-design.md](../conventions/cli-design.md) §11 |
| `evolve-commands.md` lists 14 strong dead-verb candidates, 22 weak candidates, and 19 loop-only or config gaps. | [evolve-commands.md](../reference/evolve-commands.md) §4, §5.2 |
| [AGENTS.md](../../AGENTS.md) forbids control values from environment variables. | [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) F1.13 |

## Goals and non-goals

Goals:

1. Guard every new or changed verb with `evolve cli lint`.
2. Map each of the 15 policy deviation rows to one component.
3. Give each component one inbox item that links back to this plan.
4. Close loop-only and effective-policy read gaps with standard inspect verbs.

Non-goals:

- Edit Go source files or rename verbs in this plan cycle.
- Decide open questions `O1` or `O2` without operator approval.
- Change the JSON envelope or exit table of [cli-contract.md](../architecture/cli-contract.md).

## Candidate designs

Each design scores 1 (poor) to 5 (best) across five weighted criteria.

| Criterion | Weight | A: One-shot rewrite | B: Five-component phased move |
|---|---|---|---|
| Migration safety (no caller breaks) | 3 | 1 | 5 |
| Regression guard from day one | 3 | 2 | 5 |
| Small lane-sized PRs | 2 | 1 | 5 |
| Dead-code avoidance before renames | 2 | 3 | 5 |
| Total (maximum 50) | | 17 | 50 |

Design A puts all renames, exit codes, and new verbs into one branch. That branch touches dozens of files and breaks scripts in one step.

Design B wins because it ships `evolve cli lint` first, drops dead verbs next, and then moves live verbs with one-release aliases.

What changes our mind: if `CC-5` finds callers for every candidate verb, `CC-5` retires zero verbs and closes with proof.

## Decisions

| Id | Decision | Source | Rejected options and why |
|---|---|---|---|
| D1 | Build `evolve cli lint` and registry-driven help first as `CC-1`. | R1, R7 | Rename first: new verbs can drift before a lint exists. |
| D2 | Retire dead verbs in `CC-5` before rename batches in `CC-2`. | [evolve-commands.md](../reference/evolve-commands.md) §5.2 | Rename before audit: wastes alias work on dead verbs. |
| D3 | Keep every old verb name as a hidden alias for one release with a stderr deprecation line. | R5, CD-80, CD-81 | Hard rename: breaks scripts and skills in one release. |
| D4 | Unify exit code 10, `--` flags, `--dry-run`, and envelopes in `CC-3`. | R2, R3, R4, CD-51 | Fix flags per file without a shared rule: leaves drift behind. |
| D5 | Add read-only inspect verbs with `--json` envelopes in `CC-4`. | [evolve-commands.md](../reference/evolve-commands.md) §4.1, §4.2 | Leave loop state in internal files: forces log scraping. |

## Deviation map

Every row below copies its `Rule` and `Count` cells verbatim from [cli-design.md](../conventions/cli-design.md) §11.

| Rule | Count | Component |
|---|---|---|
| CD-30 | 45 of 127 | CC-1 |
| CD-04 | 38 of 127 | CC-2 |
| CD-04, CD-05 | 17 | CC-2 |
| CD-35 | 61 of 127 | CC-1 |
| CD-06 | 15 | CC-2 |
| CD-20 | 11 | CC-3 |
| CD-20 | 4 | CC-1 |
| CD-05 | 3 families | CC-2 |
| CD-31 | 2 of 3 | CC-1 |
| CD-51 | 3 probes | CC-3 |
| CD-62, CD-63 | 3 | CC-3 |
| CD-13 | 11 literals | CC-2 |
| CD-41 | partial | CC-3 |
| CD-81 | 0 | CC-2 |
| CD-45 | 0 (open question O1) | CC-1 |

## Components

| Id | Component | Inbox item |
|---|---|---|
| CC-1 | Add evolve cli lint, registry-backed help, and reference drift check | `cli-conformance-c1-cli-lint` |
| CC-2 | Add deprecation aliases and run rename batches | `cli-conformance-c2-rename-batches` |
| CC-3 | Unify exit codes, long flags, preview flags, and envelopes | `cli-conformance-c3-exit-codes-flags` |
| CC-4 | Add inspect verbs for loop-only gaps and effective policy | `cli-conformance-c4-inspect-verbs` |
| CC-5 | Review and retire dead verbs after caller check | `cli-conformance-c5-retire-dead-verbs` |

Each component starts with a failing test before production code changes:

- `CC-1`: builds `evolve cli lint` with a shrink-only baseline, generates top-level `--help` from `commands`, shortens summaries, and checks reference drift.
- `CC-2`: adds a `Deprecated` field to `subcommand`, prints the stderr notice, and renames hyphenated, plural, split, and avoided-word verbs in batches.
- `CC-3`: fixes usage exit code 10 at top level and subcommands, replaces `-json` and `-project-root` usage text, unifies `--dry-run`, and extends `--json` envelopes.
- `CC-4`: adds read-only inspect verbs (`policy show`, `admission explain`, `gate list`, `gate run`, `ci attribute`, `tokens report --by`, `msg read`, `wave status` host-pressure).
- `CC-5`: checks every caller of the 14 strong and 22 weak dead-verb candidates in `go/`, `scripts/`, `.github/`, `skills/`, and `agents/`, then retires confirmed dead verbs.

## Order

1. Run `CC-1` first so `evolve cli lint` blocks any new violation.
2. Run `CC-5` next so dead verbs leave the registry before renames start.
3. Run `CC-4` after `CC-1` so new inspect verbs obey the lint from day one.
4. Run `CC-3` after `CC-1` to unify exit codes, long flags, and previews.
5. Run `CC-2` after `CC-1` and `CC-5` to add aliases and rename live verbs.

## Verification

| Check | Before | Target |
|---|---|---|
| `evolve cli lint --json` baseline entries | unbuilt (15 deviation classes) | shrinks to 0 across CC-1 to CC-5 |
| `evolve docs ste-lint --strict` on this plan | 0 errors | 0 errors |
| `evolve inbox lint` on component items | 0 warnings | 0 warnings |
| `evolve --help` coverage | 82 of 127 verbs | 100% of active non-alias verbs |
| Usage error exit code | 0, 1, 2, or 10 | 10 across all verbs |

## Risks

| Risk | Control |
|---|---|
| A rename breaks a caller in scripts, skills, or CI. | Keep the old name as a hidden alias with a stderr warning for one release. |
| A retired verb still has an external or dynamic caller. | Search all tracked files and tests before removal in `CC-5`. |
| The baseline file in `CC-1` grows when a PR adds a verb. | Fail `evolve cli lint` when any baseline count grows or a new verb violates a rule. |
| Help text and [evolve-commands.md](../reference/evolve-commands.md) drift again. | Run the reference drift check inside `evolve cli lint`. |

## Open questions

- **O1 (`NO_COLOR`):** [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) §9 asks if color presentation can read the `NO_COLOR` variable. [AGENTS.md](../../AGENTS.md) forbids control values from the environment. Until the operator decides, `evolve` reads no `NO_COLOR` variable and uses `--no-color` plus terminal checks only.
- **O2 (bare `release`):** [cli-interface-design-2026-11.md](../research/cli-interface-design-2026-11.md) §9 asks if bare `evolve release` keeps its pipeline run or requires `evolve release run`. Until the operator decides, `CC-2` keeps bare `release` as a one-release alias of `release run`.
