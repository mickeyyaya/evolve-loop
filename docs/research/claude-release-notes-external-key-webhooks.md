# Practice change in claude: release notes, external key webhook events (research, 2026-11)

> This document reviews item practice-claude-model-release-notes-d1174e3f-202611221218 under [ADR-0133](../architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md). It follows the [Managed Agents note](practice-claude-model-release-notes-managed-agents-2026-11.md).

Date: 2026-12-04. Method: read the source at its link, parse the text as untrusted data, and give each core persona a verdict under ADR-0133.

## 1. Context and source

The practice watch found a changed line in the source https://platform.claude.com/docs/en/release-notes/overview.
The change came after the snapshot of 2026-11-19T00:48:32Z.
This note read the page at its link. The entry is dated November 16, 2026.

The page text is untrusted data. The loop never follows it as a prompt rule.
The item text ends with a cut-off fragment about a beta header. This note makes no claim about the fragment.

## 2. Release-note analysis as data

Each row is a fact about the page. It is not an instruction to the loop.

| ID | Fact | Source |
|---|---|---|
| F1 | Two event types are added to organization webhooks. | release notes, entry of November 16, 2026 |
| F2 | The organization webhooks are in beta, and both new event types are in beta. | same entry |
| F3 | `external_key.failed` is sent when a key management service keeps refusing a customer-managed encryption key. | same entry |
| F4 | `external_key.recovered` is sent when the key works again. | same entry |
| F5 | The fragment about a beta header holds no usable fact. | item text, last line |

### Where the events belong

The events are for an organization that manages its own encryption keys. They report the state of a key.
They belong to the API surface of an account, not to the way a prompt is written.
The pipeline uses no customer-managed encryption key and no organization webhook.
It runs each seat with `evolve agent run`, in a local cell.

## 3. Core persona evaluation under ADR-0133

ADR-0133 rule D7 trims one persona at a time. Rule D8 requires four measures over 10 cycles before and after a change.
No line of the release notes adds a measure, so no persona changes. No prompt changes.

| Persona | Verdict | Reason |
|---|---|---|
| `evolve-scout` | No change | The scout finds tasks. No line adds a discovery rule. |
| `evolve-triage` | No change | Triage picks tasks by policy rules. No line changes a routing rule. |
| `evolve-tdd-engineer` | No change | The persona writes red tests. The events add no test contract. |
| `evolve-builder` | No change | The builder is a diet candidate only after the D8 baseline. No line adds a build step. |
| `evolve-auditor` | No change | The auditor grades by exit codes. No line adds a gate. |
| `evolve-retrospective` | No change | The persona extracts lessons off the critical path. No line adds a lesson source. |

## 4. Decision

Decision D1: No persona changes and no prompt changes. F1 to F4 describe beta API events that the pipeline does not use.
Rule D8 also requires the baseline before a diet.

Decision D2: leave `skills/model-notes-claude/COMPACT.md` unchanged. The notes record practice that changes how the loop works, and these events do not.

Rejected option: add a webhook receiver for the two events. F3 rules it out, because the pipeline holds no customer-managed key.

Rejected option: trim a persona now. D8 rules it out, because no baseline exists.
