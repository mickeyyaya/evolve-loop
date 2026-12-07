# Build Explanation — Cycle 2838

## Build Binding
- Cycle: 2838
- Base SHA: 5c44be1624d403b3fc8fdc37b2f8418c0dc4eddf

## Summary
A local-source batch now retires the origin CI keys of a main-red stop. It emits the KEYS_RETIRED signal and lands. A github-source batch keeps those keys.

## Rationale
At a local main source no origin CI exists, so no run can turn an origin CI key green. The hold kept such a key until a green tip record existed. Retiring the key is the only outcome that lets the batch land.

## Changed Areas
- `go/cmd/evolve/cmd_integration_stop_retire.go` — registers the KEYS_RETIRED signal, retires origin CI keys, and wraps the hold so `Red` and `Admit` retire first at a local source.
- `go/cmd/evolve/cmd_integration_stop.go` — `hold()` returns the wrapper and extracts `release()` and `sourceIsLocal()`.
- `go/cmd/evolve/cmd_integration_mainstate.go` — the release on a green record retires the origin CI keys through the same helper and releases the rest.
- `docs/architecture/signal-codes.md` — regenerated to list the new code.
- `go/cmd/evolve/cmd_integration_stop_origin_keys_test.go` — integration tests for the local and github cases.
- `go/acs/cycle2838/predicates_test.go` — ACS predicates that run those tests.
- `.evolve/evals/batch-path-retires-origin-ci-keys-at-local.md` — eval graders for the task.

## Design Decisions
The retire runs only when the main source is local, so the github source keeps its keys. One helper serves both entry points. The change stays in `cmd/evolve` because `internal/selfheal` is protected.

## Verification
The four TestStopOriginKeys tests pass. The cmd/evolve integration tests pass.

## Compatibility
The signal is new. Existing signals, the stop schema and the github path do not change.

## Limitations
Only keys that `core.IsCIKey` accepts are retired. A floor key is still released by a green tip record.
