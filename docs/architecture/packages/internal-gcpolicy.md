# internal/gcpolicy

## Purpose

`internal/gcpolicy` is the zero-dependency leaf that holds the `gc` block of `.evolve/policy.json`: the vocabulary of the retention engine's configuration, split from the engine (`internal/gc`).

## Design

- **Why a leaf.** `internal/policy`, the configuration SSOT, held `GC *gc.Policy`, so configuration depended on an engine. That edge closed an import cycle the moment `gc` needed the `phasecontract` registry (`policy -> gc -> phasecontract -> phasespec -> policy`). Configuration now points at a leaf that points at nothing. The engine re-exports these types as aliases, so every `gc.Policy` call site is unchanged. `cyclestate` and `shiperr` have the same shape.
- **Zero means defaults.** The zero `Policy` resolves through `WithDefaults`. `Mode` is `off`, `shadow` or `enforce`. An absent mode resolves to `shadow` (discover, plan and log a manifest, no mutation). `enforce` adds the apply step and is always an explicit operator decision.
- **Retention ladder.** `RunsPolicy.KeepFull` keeps the newest N run directories in full (by mtime, live or not; live runs are protected independently of the count). Beyond it, a dead run strictly older than `ArchiveAfterDays` moves under `<evolve>/archive/runs/`, and one strictly older than `DeleteAfterDays` is deleted. Delete wins over archive.
- **Worktree grace.** `WorktreesPolicy.KeepRecent` keeps the newest N fully eligible candidates (merged, clean, dead). `MinAgeMinutes` leaves a younger candidate alone, which covers the create-to-lease-write race.
- **Other TTLs.** `SalvageTTLDays` prunes `<evolve>/operator-salvage` (default 30). `LogsTTLDays` sets the default 30-day TTL across all three log categories: `dispatch` (`dispatch-logs/*.log`), `loop` (`logs/<run-id>*`), and `console` (`loop-*.log`, `wave*.log`, `logs/batch-*.log`). `TrackerTTLDays` prunes the `.ephemeral` subtrees of kept runs (default 7).
- **The sentinel block.** `Policy.Sentinel` holds the settings of the host sentinel ([internal-hostsentinel.md](internal-hostsentinel.md)). The keys are `interval_s`, `repeat_s`, `orphan_servers_max`, `orphan_processes_max`, `hold_max_s`, `release_budget_s` and `no_progress_bytes`. Each zero value takes its compiled default. The two stage keys `sentinel.hold.stage` and `sentinel.release.stage` use the typed `SentinelStage`. Only the value `enforce` enforces, and every other value is shadow.

## Invariants

- **No invented deletion horizon.** `WithDefaults` never defaults `ArchiveAfterDays` or `DeleteAfterDays`. Zero means never, and a retention engine must not invent a horizon the operator did not ask for. Pinned by `TestWithDefaults`.
- **Defaults never overwrite an operator value**, and `WithDefaults` is a value copy. Pinned by `TestWithDefaultsPreservesExplicitValues`.
- **The JSON tags are a wire contract.** Operators write them under `gc`, and `internal/policy` embeds the struct, so a tag change is a silent config break. Pinned by `TestPolicyJSONRoundTrip`.
