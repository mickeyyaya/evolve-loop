# Build Explanation — Cycle 2829

## Build Binding
- Cycle: 2829
- Base SHA: 48fe9951187fcc7269fb49fc62cee03b5490c987

## Summary
Each CLI verb in `go/cmd/evolve` registers itself through `registerVerb` from an `init` function in its own source file. `go/cmd/evolve/registry.go` holds zero `subcommand` rows.

## Rationale
Moving verb rows out of the central slice removes `registry.go` as a shared edit point for concurrent lanes that add CLI verbs. `commandOrder` and `renderHelp` keep top-level help and alias resolution deterministic.

## Changed Areas
- `go/cmd/evolve/cli_reachability_check.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_acs.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_aggregator.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_apicover.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_archive.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_audit_calibration.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_auth.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_backups.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_boundary.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_branches.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_bridge.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_campaign.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_carryover.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_checkpoint.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_ci.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_cli.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_cli_routing.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_clihealth.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_cloud.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_code.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_comments.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_compose.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_context.go` — registers the `context` verb from its own file so `registry.go` holds zero verb rows.
- `go/cmd/evolve/cmd_contextfillcorrelate.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_continuation.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_control_plane_verbs.go` — registers `landing`, `selfheal`, `agent`, and `stage` from a dedicated file so protected control-plane files stay unmodified.
- `go/cmd/evolve/cmd_convergence.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_cover.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_cycle.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_cycle_health.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_dashboard.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_detect_cli.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_docs.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_dossier.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_events.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_failures.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_fanout_dispatch.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_flags.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_fleet.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_floor.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_gc.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_guard.go` — registers the `guardcmd` verbs from their own file so `registry.go` holds zero verb rows.
- `go/cmd/evolve/cmd_guidance.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_handoff.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_inbox.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_install.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_integration.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_issue.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_kb.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_ladder.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_land.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_ledger.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_lessons.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_logs.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_loop.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_loop_stop.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_models.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_msg.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_names.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_ops.go` — registers the `opscmd` verbs from their own file so `registry.go` holds zero verb rows.
- `go/cmd/evolve/cmd_phases.go` — registers the `phasecmd` verbs from their own file so `registry.go` holds zero verb rows.
- `go/cmd/evolve/cmd_postmortem.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_pr.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_practice.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_prune_ephemeral.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_quality.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_ratchet.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_rebuild.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_release_promote.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_release_verify_binaries.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_release_verify_clis.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_resetsha.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_routing.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_salvage.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_scan.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_selfcheck.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_setup.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_ship.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_signals.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_skill_inventory.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_skills.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_soak_report.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_solution.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_status.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_subagent.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_swarm.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_syncmain.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_test_audit.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_test_scoped.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_tokens.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_treewalk.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_verdicts.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_version.go` — registers the `version` verb from its own file so `registry.go` holds zero verb rows.
- `go/cmd/evolve/cmd_wave.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_worktree.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/cmd_yaml.go` — adds an `init` call to `registerVerb` so its verb registers itself without a row in `registry.go`.
- `go/cmd/evolve/help.go` — registers the `help` verb through `registerVerb` and provides `wrapVerbHelp` so each self-registered verb serves `--help`.
- `go/cmd/evolve/registry.go` — removes the static subcommand table, adds `registerVerb` and `commandOrder`, and keeps `lookupCommand`, `runVersion`, and `runHelp` so new verbs add zero edits to this file.

## Design Decisions
Each `init` call passes its `subcommand` value to `registerVerb`, which rejects duplicate names and wraps `--help` through `wrapVerbHelp`. It sorts `commands` by `commandOrder` with alphabetical fallback for new verbs, and refreshes `helpRegistry` and `usage`.

## Verification
`go test -tags acs -count=1 -v ./acs/cycle2829` verifies self-registration without editing `registry.go` and checks drift detection. `go test -count=1 -run ^TestHelpOutputIsUnchangedWhenVerbsRegisterThemselves$ ./cmd/evolve` and `go vet ./cmd/evolve` verify unchanged help output and consumer health.

## Compatibility
The `subcommand` struct, `commands`, `helpRegistry`, `usage`, `lookupCommand`, `runVersion`, `runHelp`, and the exact top-level help, verb help, and alias resolution remain unchanged.

## Limitations
The `commandOrder` index keeps the existing help order for existing verbs. A new verb without an entry in `commandOrder` appends after ordered verbs in alphabetical order by name.
