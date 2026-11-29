# Wave 3 retrospective: a lane stalled

- **Status:** scoped, 2026-01-08.
- **Window:** 2026-01-08T00:00:00Z to 2026-01-08T12:00:00Z. **Trigger:** T4, the operator asked.
- **Bundle:** `knowledge-base/incidents/2026-01-08-wave-3-retrospective/`.

## Timeline

| Row | Time (UTC) | Event | Source | Known at the time | Amends |
|---|---|---|---|---|---|
| T1 | 2026-01-08T05:05:05Z | Lane 2 printed no line for 45m. | 2026-01-08-wave-3-retrospective#src-01 | yes | |
| T2 | about 05:30 | The host load rose to 70. | | no | |

## Themes

| Theme | Records | Timeline rows | Verifier |
|---|---|---|---|
| Host load stalls lanes | 2026-01-08-lane-2-stalled | T1, T2 | |

## Causes

| Cause | Status | Deciding step | Executing step | Intervention proof | Rejected alternatives |
|---|---|---|---|---|---|
| The host load stalled lane 2. | confirmed | | | | |

## Actions

| Id | Class | Type | Tier | Owner | Item | Priority | End state | Expiry |
|---|---|---|---|---|---|---|---|---|
| A1 | lane-stalled | prevent | weakest | console | | | a runbook line | |
