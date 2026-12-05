# Build Explanation — Cycle 2789

## Build Binding
- Cycle: 2789
- Base SHA: b17e29a80a822cee7def42347ab94739871f8af7

## Summary
The wave report can now fold four more things as shadow data. They are composed verify time and p_int, CPU and peak memory of the floor and the scan, and the miss reason of each package. The composed verify lines are emitted in a real wave. The floor and scan usage lines are not yet emitted (see Limitations). No gate, admission or ship decision reads them.

## Rationale
The plan component T0 needs a measured base before any throughput change. Each measure is one signal line per event, and one reader in `lanetime` folds the lines into the wave report. This reuses the existing signal center and the existing `BaseOf` reader, so no new store exists.

## Changed Areas
- `go/internal/lanetime/base.go` — `Base` gains the composed verify, floor, scan and cache measures, and the collector feeds them.
- `go/internal/lanetime/base_t0.go` — new fold of the signal lines into p_int, CPU-seconds, peak RSS and miss reasons per gate.
- `go/internal/lanetime/read.go` — the signal line reader accepts the new field names.
- `go/internal/lanetime/base_t0_test.go` — tests of each fold, including the null case.
- `go/internal/rusage/rusage.go` — new package that reads CPU-seconds, peak memory and the exit code of a finished process.
- `go/internal/signalcenter/event.go` — the codes for the composed verify and the test usage lines.
- `go/internal/signalcenter/registry.go` — registration of those codes under the host module.
- `go/internal/core/composition_carryforward.go` — each path of the composed verify emits one timed outcome.
- `go/internal/phases/ship/scanshadow.go` — the scan records one miss reason for each package and emits the tally.
- `go/.apicover-enforce` — enrolls the new `internal/rusage` package in the repo-wide apicover gate.
- `go/.darwin-set` — keeps the darwin test set in line with the moved usage code.
- `go/cmd/evolve/cmd_composition_wiring.go` — passes the gate cause and timing of the composed verify to the emitter.
- `go/cmd/testrusage/main.go` — reuses `rusage.ExitCode` instead of its own copy.
- `go/cmd/testrusage/rusage_other.go` — removed; the platform code now lives in `internal/rusage`.
- `go/cmd/testrusage/rusage_unix.go` — moved to `internal/rusage/rusage_unix.go`.
- `go/internal/ciparity/composedgates.go` — adds the gate cause that the composed verify signal reports.
- `go/internal/ciwatch/classify_source.go` — uses the shared timeout panic prefix of `ciparity`.
- `go/internal/core/identity_carry_forward.go` — calls the timed emit on the identity path.
- `go/internal/phases/ship/scanshadow_enforce.go` — emits the tally on the enforce path too.
- `go/internal/rusage/doc.go` — package note.
- `go/internal/rusage/rusage_other.go` — usage reading for platforms without rusage.
- `go/internal/rusage/rusage_unix.go` — usage reading and exit code for unix.

## Design Decisions
p_int divides red verifies by green plus red verifies. The outcomes infra, main_red and fence_broken do not judge the change. They stay out of the divisor but count in the time. An empty set gives an explicit null, never zero.

## Verification
The ACS predicates of cycle 2789 pass and the ACS suite reports red=0. The changed `lanetime` and `rusage` packages have 100% statement coverage and full apicover.

## Compatibility
The existing `ship_window` keys of the wave report do not change. The new keys only add to the JSON.

## Limitations
The text form of `evolve wave latency` does not print the new measures yet. The JSON base carries them.

No production path emits `HOST_TEST_RUSAGE` yet. The scope and emit seams were removed because no production file called them. A real wave writes no `HOST_TEST_RUSAGE` line and no `SHIP_SCAN_SHADOW_TALLY` line of the build floor. The floor CPU, the peak memory and the cache-miss reasons of the floor stay empty. The wiring needs edits in protected paths: a scope in the floor checks of `go/internal/core/repo_contract_floor.go` and a call in `runGoTestJSONArgs` of `go/internal/phases/ship/repocontract.go`. The build handoff floor refuses a cycle that edits those files, so a console ship must make them.
