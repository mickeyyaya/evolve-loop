# Build Explanation — Cycle 2858

## Build Binding
- Cycle: 2858
- Base SHA: c46156537065810aafa5dfe7219372f417058d28

## Summary
The command `evolve issue restart-check` is new. The boundary runs it before `loop-stop --release`. A brake retrospective must show containment, a countermeasure and a monitor before the brake is released. The mode is `shadow` unless the policy file says `enforce`.

## Rationale
Plan D31 and ADR-0175 decisions 16 to 19, 25 and 26 ask for this gate. The check lives in `incidentkb`, which already parses retrospectives and owns the hash-chained timeline. The verb in `cmd/evolve` only reads the check-in, the policy and the project root. This keeps one home for each rule. The mode comes from `incident.restart.mode` in `policy.json`, so no environment key can change it.

## Changed Areas
- `go/internal/incidentkb/retro_restart.go` — adds the restart reading, the proof evaluation, the record rewrite, the open-brake listing and the override row.
- `go/internal/incidentkb/retro_action.go` — decodes the `pr` field of an action, which the countermeasure check needs.
- `go/internal/incidentkb/retro_ledger.go` — adds the `restart-override` timeline kind.
- `go/internal/incidentkb/retro_restart_test.go` — tests each new export of `incidentkb`.
- `go/internal/incidentkb/apicover_named_test.go` — names each new export for the apicover gate.
- `go/internal/policy/incident.go` — adds `incident.restart.mode` with the default `shadow`.
- `go/internal/policy/incident_retro_test.go` — tests the default and the override of the mode.
- `go/cmd/evolve/cmd_issue_restart_check.go` — adds the verb with `--record` and `--override`.
- `go/cmd/evolve/cmd_issue_restart_check_test.go` — holds the red-first tests of the task.
- `go/cmd/evolve/cmd_issue_restart_check_prod_test.go` — covers the production check-in reader and the error paths.
- `go/cmd/evolve/cmd_issue.go` — routes `restart-check` and lists it in the usage.
- `go/cmd/evolve/cmd_boundary.go` — adds the check step before the release and a production handler for the `issue` verb.
- `go/acs/cycle2858/predicates_test.go` — holds the eight predicates of the cycle.
- `.evolve/evals/incident-retro-i21-restart-gate.md` — holds the graders of the task.
- `docs/architecture/packages/internal-incidentkb.md` — describes the restart gate.
- `docs/plans/incident-retrospective-2026-11.md` — marks the verb as built.
- `docs/explain/builds/cycle-2858-01m9ar17vdt37mn1yajwvs7w0y.md` — this explanation.

## Design Decisions
The design has three parts: containment, the proof checks and the override.

Containment is the trigger step of the retrospective reading OK in a new check-in. Any other reading is not containment. An unreadable check-in is not containment. A trigger step that the check-in does not list is not containment. A retrospective that no brake triggered needs no check-in.

The countermeasure needs a confirmed cause with a stored proof and a strong action whose PR resolves. The monitor needs checks above zero and a class entry for each live cause.

An override needs a reason, writes one timeline row and leaves the readings and the status unchanged. A passed gate moves `actions-filed` to `restart-gated`. A refused gate or a shadow continue never moves the record. The boundary step is not advisory, so a refusal stops the boundary with the brake held.

## Verification
The named tests of the task pass, and the eight predicates of the cycle pass. The new `incidentkb` file and the new verb file have full statement coverage.

## Compatibility
The default mode is `shadow`, so a boundary with no policy key continues after a failing gate and logs it. No existing verb changes. The `PR` resolver still reads `git log --all`, so a PR that merged on a branch other than main also resolves.

## Limitations
The mode flip to `enforce` is an operator edit of `policy.json`. The gate does not yet read the monitor results of later waves.
