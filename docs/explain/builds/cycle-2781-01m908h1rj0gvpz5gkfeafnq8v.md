# Build Explanation — Cycle 2781

## Build Binding
- Cycle: 2781
- Base SHA: c58b204c8b4a867f0b25d9f659415c84e451aac7

## Summary
`Center.Emit` now emits a `SIGNALCENTER_FIELDS_TRUNCATED` WARN event when an event has more than `MaxFields` (12) valid fields. The WARN names the dropped keys and the code of the event. A new guard reads the registered code docs and names each code that declares more than 12 fields. `LATENCY_SPAN` was over the limit, so a new code `LATENCY_CALL_SPAN` now carries the L0 call fields.

## Rationale
The old `boundFields` dropped extra fields and left only a `fields.truncated` count. An emitter can lose its key fields and nobody sees it. The WARN is raised in `Center.Emit` and not in `Normalize`, so the contract of `Normalize` stays the same. The guard parses `fields.<key>` lists from the docs. This avoids a change to the `RegisterCode` signature for all callers.

## Changed Areas
- `go/internal/signalcenter/fieldlimit.go` — adds `DeclaredFieldKeys`, `FieldOverflow` and `FieldOverflows`. Tests use them to find each registered code that declares more than `MaxFields` keys.
- `go/internal/signalcenter/normalize.go` — adds `CodeFieldsTruncated`. The normalizer also returns the sorted list of dropped valid keys. The signature of `Normalize` does not change.
- `go/internal/signalcenter/center.go` — `Center.Emit` emits one WARN of kind `KindRegistryDrift` with `fields.code` and `fields.dropped_keys` when valid keys are dropped.
- `go/internal/signalcenter/event.go` — adds `CodeLatencyCallSpan`. L0 call span fields move to it, so `LATENCY_SPAN` stays at 12 fields.
- `go/internal/signalcenter/registry.go` — registers the new code and trims the `LATENCY_SPAN` doc to 12 fields. The `end` value is in `Event.TS`, and `trace` is in `Event.RunID`.
- `docs/architecture/signal-codes.md` — the generated code table now lists the new and changed codes.

## Design Decisions
- `Normalize` stays silent about field bounds. `Center.Emit` raises the separate WARN and does not change the code or severity of the original event.
- A key that fails the key pattern is still dropped without a WARN. The WARN covers only valid keys that exceed `MaxFields`. See Limitations for the one case where a valid key is also dropped without a WARN.
- `LATENCY_SPAN` keeps 12 keys. The call fields `ttft_ms`, `ttft_source`, `tokens_in`, `tokens_out` and `cache_read` move to `LATENCY_CALL_SPAN`.

## Verification
- Package tests in `internal/signalcenter` pass, with the `TestFieldLimit_*` and `TestEmit_*` tests.
- The `cmd/evolve` registry guard and the doc sync test pass.
- The ACS suite for cycle 2781 reports 266 green and 0 red.

## Compatibility
Callers of `Normalize` and `RegisterCode` do not change. `Center.Emit` emits one more event only when more than `MaxFields` valid keys are present.

## Limitations
The guard reads `fields.<key>` lists from doc strings. It does not enforce a field schema at the `RegisterCode` call. A future doc must name its fields in this form.

The WARN does not cover one case. An event can have exactly `MaxFields` valid keys and one or more keys that fail the key pattern. Then the normalizer drops the last kept valid key (`go/internal/signalcenter/normalize.go:119-139`). It makes room for the `truncated` count. No WARN names this key, because the valid keys do not exceed `MaxFields`.
