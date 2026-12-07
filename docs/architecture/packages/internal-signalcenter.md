# internal/signalcenter

## Purpose

`internal/signalcenter` is the one event stream that host-side components produce into and the orchestrator listens to. It is a leaf: the standard library plus `internal/log` for the bounded-field sanitizer. `core`, `bridge` and `cmd` import it, and it imports none of them. Design: `docs/architecture/signal-center-design.md` (ADR-0101).

The quality indexes (ADR-0153, proposed) plan to publish through this package as module `quality`. The spec of record is [llm-quality-indexes.md](../llm-quality-indexes.md) §5. Until component Q1 lands, the module, the kinds and the codes do not exist here.

## Design

- `Event` is the one schema. `Emit` stamps `SchemaVersion`, `Seq`, `PID` and `TS`. Producers fill the rest. The schema has no nested structs, so one event is one greppable line. Structured detail goes in the artifact that `fields.path` names.
- `Module` and `Kind` are closed sets. `Code` has the form `MODULE_SNAKE_CASE` and is registered by its owning module. `Severity` follows the schema-1.0 contract: INFO (10) logs only, WARN (20) notes and flags, and INCIDENT (30) acts.
- `Center` is the process-scoped fan-out. A nil `*Center` is a Null Object. Every method is safe and does nothing.
- The sinks are listeners. `NDJSONSink` is the durable record, one file per cycle. `StderrSink` is the one module-tagged line renderer. `ConsoleSink` is the stderr half at WARN and above. The composition roots share that threshold.
- `Summary` is one listener's per-cycle view. It follows the current cycle by itself.
- `ExpectedSignals` tracks start/end pairs. Its `SIGNAL_EXPECTED_ABSENT` warning names the open start in reason and fields: cycle, phase, run_id and start time.

## Invariants

- Listeners observe and never decide (ADR-0101, decision 5).
- Delivery order: `Emit` normalizes, stamps the sequence number and enqueues under the lock. The first emitter that finds no drain in progress drains in `Seq` order. It delivers to a snapshot of the listeners, outside the lock. A re-entrant or concurrent emitter enqueues and returns. Every listener observes one total order, and `Seq` proves it in the durable record.
- A listener may call `Emit`. Re-entrancy is queued, so it never deadlocks.
- `Flush` must never be called from inside a listener. The drain that runs that listener is the one `Flush` waits for.
- A listener that panics is unsubscribed. The panic is reported to the others as a `signalcenter.listener_panicked` INCIDENT. The incident names the function that the runtime reports for the listener, so it names what was dropped.
- `Normalize` never rejects an event. Each violation is recorded in `fields.drift`, and the first one becomes the code. The raw values survive under `raw_*` keys. The severity rises to at least WARN, so drift stays visible in the file the operator reads. `Reason` strips control and format runes without the 512-rune field cap so multi-part reasons stay whole up to `MaxLineBytes`.
- A rendered line is capped at `MaxLineBytes`, so one `O_APPEND` write stays atomic. Fields go first, largest first. Then `Reason` is cut to fit with an ellipsis. JSON escaping can inflate a rune to six bytes, so the cut re-measures until the line fits. An empty `Reason` always fits, so the loop ends.
- `SixParts`, `PartError`, and `CompareSixParts` (`sixparts.go`) format and validate six-part signal reasons (`operation`, `item`, `cause`, `evidence`, `impact`, `next step`). A missing part, empty value, or bare `unknown` returns `*PartError`; any other difference returns a plain error.
- `Origin`, `Phase` and `RunID` are bounded by `MaxIdentRunes`. They are identifiers, never prose.
- The sink's lock is released before a drop report is emitted. A listener can run outside a drain. An emit that drains synchronously re-enters `write`.
- A pending drop count is reported once, on the next successful write. A partial write, such as a disk that fills mid-line, counts as a drop. The bytes already on disk stay. A cycle file may therefore carry one broken line, and readers must tolerate it.
- An event with no workspace yet (cycle path `""`) stays in the recent window and counts as a drop.
- `RegisterCode` records a conflicting registration instead of panicking. A duplicate code is a review defect, not an availability event. `TestRegistryConflicts_RealRegistryIsClean` asserts that the list is empty.
- `Summary` follows the current cycle. A newer cycle resets the view. An older event is ignored. Process-level events (cycle 0) count toward the current cycle. A loop process that runs many cycles therefore needs no external reset.
- The recent window defaults to 256 events (`defaultRecentLimit`).

## Findings

- Each severity tier has one numeric home, `severityLevels`, with the values held in `infoLevel`, `warnLevel` and `incidentLevel`. A new tier needs a schema change, because the contract has no fourth tier.
- Two shadow-stage codes joined the registry on 2026-11-15. They are `AUDIT_CASCADE_SHADOW` (module `audit`) and `PARALLEL_EVALUATE_SHADOW` (module `parallel.evaluate`). A code must start with the upper-case name of its module. The new module `parallel.evaluate` gives its code an owner. The `TIA_SHADOW` code and the `tia` module retired on 2026-11-19. The closed module set holds 41 modules.
- The code `FIX_PROOF_MISSING` joined the registry with the new module `fix.proof`, which has the prefix `FIX_PROOF_`. The ship phase emits it as a WARN of kind `ship.warning` when a manual fix commit has no usable `Fix-Journey` trailer. It blocks nothing. The closed module set holds 44 modules.
- `LockWait` in `lockwait.go` is the one home of the event `HOST_VERIFY_LOCK_WAIT`. It holds the outcome words (`acquired`, `abandoned`, `unserialized`), the severity rule (INFO for `acquired`, WARN for the others), the reason text and the field keys. Two producers call it: `verifylock.Observer` (every acquire, with `position` and `queue_len`) and the audit gate `ciparitygate` (a contended acquire only, with `gate`). A new producer calls `LockWait.Event` and does not copy the schema.
- The code `HOST_DISK_LOW` joined the registry with the new module `host`. The cycle start emits it as a WARN of kind `loop.warning` when the disk guard pauses dispatch. It emits it again with `outcome=gave_up` when the maximum pause passes. Its fields are `free_pct`, `pause_pct`, `path` and `outcome`.
- The codes `SHIP_WINDOW_ACQUIRED` and `SHIP_WINDOW_RELEASED` joined the registry with the module `ship` (throughput T0, D5). Both holders of the ship window emit them as kind `ship.warning`. The fields are `holder`, `wait_ms` or `hold_ms`, and `outcome`. The severity is INFO, and WARN for a `cancelled` or `error` grant and a `lost` release. `TestRegistry_TheShipWindowCodesAreOwnedByTheShipModuleWithTheirFields` pins the owner and the fields.
- The code `LOG_ACCESS_SHADOW` joined the registry with the new module `log` (2026-11-21). `evolve logs --as PHASE` appends it as a WARN of kind `runner.warning` when a phase reads a log layer that its `log_access` does not declare. Its fields are `layer`, `declared` and `verb`.
- The kind `host.sentinel` joined the closed kind set on 2026-11-21. The host sentinel ([internal-hostsentinel.md](internal-hostsentinel.md)) uses it for its `HOST_*` records. The project stream keeps the kind, as it does for the legacy kinds.
