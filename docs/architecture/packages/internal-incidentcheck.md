# internal/incidentcheck

> Plan: [incident knowledge base](../../plans/incident-knowledge-base-2026-11.md), component I10.

## Purpose

`internal/incidentcheck` is the one definition of the incident check of a repository. `evolve issue check` and the commit gate both call it. Two copies of the check can drift apart, so the repository keeps one.

## Design

- **`Repo`.** It runs `incidentbundle.CheckAll` and `incidentkb.CheckAll`. It merges the problems of both under the incident id, and it returns the legacy ids of the record check.
- **Report.** `Report.Problems` maps an id to its problems. `Report.Legacy` lists the ids that the legacy rule skips.
- **Secret scan.** The bundle check scans each bundle copy with `redact.Secrets` and `redact.EntropyRuns`. The check does not scan the records under `docs/incidents/`. Decision D13 limits the scan to `knowledge-base/incidents/`, and a record names file paths and digests that the entropy rule refuses without cause.

## Invariants

- The commit gate runs `Repo` when a changed path is under `knowledge-base/incidents/` or `docs/incidents/` (`TestRun_AnInvalidIncidentRecordRefusesTheCommitAndNamesIt`). CI runs `evolve issue check`, which calls the same function.
- A new check of the whole repository goes into `Repo` only. The gate and `evolve issue check` then get it together.
- `evolve issue check <id>` checks one record. It joins `incidentbundle.Check` and `incidentkb.Check` in `cmd/evolve`, and it is not part of `Repo`. A new per-record check goes into both paths.
