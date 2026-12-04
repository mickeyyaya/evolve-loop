# Build Explanation — Cycle 2767

## Build Binding
- Cycle: 2767
- Base SHA: a3848d1710f8b73a277ec76bacec64019bf95bd1

## Summary
Red local-CI tier records now keep the indented message lines under each `--- FAIL` block inside the 4096-byte cap. `evolve integration batch` prints those failure lines when a local batch tier turns red.

## Rationale
`failureLines` in `go/internal/integration/tieroutput.go` matched only single failure header lines. That dropped `t.Errorf` messages when passing output pushed them out of the 4096-byte tail. Extending `failureLines` to collect owned indented lines and exporting `FailureLines` lets record storage and `evolve integration batch` share one parser.

## Changed Areas
- `go/internal/integration/tieroutput.go` — tracks `--- FAIL` blocks in `failureLines`, stops on non-indented lines or `--- PASS:`/`--- SKIP:` subtests, and exports `FailureLines`.
- `go/cmd/evolve/cmd_integration_redreport.go` — adds `redReportCI`, a `LocalCI` decorator that reads the verdict record on red `Watch` and prints red tier failure lines to `warn`.
- `go/cmd/evolve/cmd_integration_local.go` — wraps `trainPorts.CI` in `redReportCI` inside `localPorts` while `MainCI` stays raw `LocalCI`.

## Design Decisions
- Kept the 4096-byte `tierOutputLimit` constant in `go/internal/integration/localci.go` unchanged so `keepOutput` still bounds stored records under failure floods.
- Placed the red-tier output print in `localPorts` through `redReportCI` rather than in `cmd_integration_batch.go` (protected) or `MainCI` (asserted as `LocalCI`).
- Filtered printed tier output through `integration.FailureLines` so `evolve integration batch` prints failure messages without tail lines from passing packages.

## Verification
Tests in `./internal/integration`, `./cmd/evolve`, and `./acs/cycle2767` verify message retention, subtest messages, unowned-line exclusion, the 4096-byte cap, and `evolve integration batch` output.

## Compatibility
`LocalCI` record schema `evolve.local-ci/1`, `tierOutputLimit` (4096 bytes), and `MainCI` port types stay unchanged.

## Limitations
`redReportCI` prints red tier failure lines only for `main_source = local` batches; GitHub-backed batches continue to point to the remote run.
