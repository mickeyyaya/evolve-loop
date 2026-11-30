# Build Explanation — Cycle 2723

## Build Binding
- Cycle: 2723
- Base SHA: 0952775e099c4ae475cfa603a7a3a4d4f6b7deb9

## Summary
The ratchet gate of testlatency fails when a package leaves too little margin to the go test timeout. The ratchet data holds the floor for each OS. The floor for darwin is 10 minutes.

## Rationale
On 2026-11-24 the macOS job hit the 30 minute timeout in cmd/evolve. The CPU ratchet did not see it. The existing macOS ratchet step already passes the darwin timeout, so a floor in the same data file reaches CI without a workflow change. No timeout or baseline value rises.

## Changed Areas
- `go/cmd/testlatency/ratchet.go` — reads `min_timeout_margin` and refuses a malformed value with exit 2. A breach names its package and its three slowest tests.
- `go/cmd/testlatency/report.go` — the margin table lists every complete package, not only the first, so the report shows what the gate judges.
- `go/cmd/testlatency/margin_test.go` — tests that the margin table lists every complete package.
- `go/cmd/testlatency/ratchet_test.go` — tests the boundary, the other-OS case, the malformed values and the preservation of the key by tighten.
- `go/.test-latency.json` — holds `min_timeout_margin` with `darwin` at `10m`.
- `docs/architecture/packages/cmd-testlatency.md` — describes the margin floor.

## Design Decisions
The floor is data keyed by OS, so no flag or code constant selects it. The check lives in the existing gate, so the fleet and sequential CI paths share it.

## Verification
`go test -count=1 ./cmd/testlatency` passes. The nine predicates of `go/acs/cycle2723` pass. The ACS suite of the cycle reports 271 green and 0 red.

## Compatibility
A ratchet file without the key behaves as before. The tighten command keeps the key when it rewrites the file.

## Limitations
The measured cmd/evolve margin on a macOS runner is known only from CI. The mutant harness that timed out left cmd/evolve in commit f92f10e886, and it is outside the darwin set, so this change adds no further speed-up.
