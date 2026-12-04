# Build Explanation — Cycle 2772

## Build Binding
- Cycle: 2772
- Base SHA: d34e99b3994866a1c1dd0fc294469fcc63b5eab7

## Summary
The `evolve gc review` verb now scans all registered checks and free host disk at wave end. It records `.evolve/gc-reviews/wave-<N>.json` and appends one `GC_REVIEW_PASS` or `GC_REVIEW_FAIL` signal.

## Rationale
`evolve gc` trimmed the cache by apparent file size and ran at the boundary without a later verification pass. Measuring allocated blocks on the cache root and comparing against the trim counter catches uncounted directories and stray files before the next wave launches.

## Changed Areas
- `go/internal/gcpolicy/gcpolicy.go` — adds `gc.review` (`cache_counter_tolerance_pct` and `checks`) so review actions, retry flags, and counter tolerance live in policy data.
- `go/internal/gc/gocache.go` — adds `allocatedBytes` and `goCacheTrimAllocatedBytes` using `st_blocks` and inode deduplication so cache size and trim counters share one block unit.
- `go/internal/gc/review.go` — implements `RunReview`, the registry guard `missingReviewRows`, shadow handling, single-pass `retry-apply`, and disk row evaluation.
- `go/internal/cli/gccmd/cmd_gc_disk.go` — extracts `classifyDiskFree` from `diskSignal` so `evolve gc` and `evolve gc review` share one free-disk classifier.
- `go/internal/cli/gccmd/cmd_gc_review.go` — implements `evolve gc review [--wave N] [--json]`, wave history lookup, record persistence, signal emission, and inbox filing.
- `go/internal/cli/gccmd/cmd_gc.go` — routes `evolve gc review` to `runGCReview`.
- `go/internal/signalcenter/event.go` — adds `ModuleGC`, `CodeGCReviewPass`, and `CodeGCReviewFail` to the closed module and code vocabulary.
- `go/internal/signalcenter/registry.go` — registers `GC_REVIEW_PASS` and `GC_REVIEW_FAIL` under `ModuleGC`.
- `go/cmd/evolve/cmd_boundary.go` — adds the advisory `gc review` step after `gc` and before `code refresh` and launch in `boundarySteps`.
- `go/cmd/evolve/cmd_wave_compose.go` — adds the same advisory `gc review` step in `waveSteps`.
- `docs/architecture/signal-codes.md` — adds the generated `GC_REVIEW_FAIL` and `GC_REVIEW_PASS` rows under `### gc`.
- `docs/operations/wave-operations.md` — documents the advisory `evolve gc review` boundary step and its outcomes.

## Design Decisions
Keeping `size` (apparent bytes) alongside `alloc` (allocated blocks) on `goCacheEntry` preserves `TrimGoCache` contracts while letting `gocache/counter` compare block allocations. Running `gc review` as an advisory boundary step after `gc` lets it inspect post-sweep state without blocking wave launches.

## Verification
All eight cycle 2772 ACS predicates pass with 100.0% coverage of `review.go` and `cmd_gc_review.go` under `TestX13Review_`. The ACS suite reports 271 green and 0 red.

## Compatibility
Existing `evolve gc`, `evolve gc check`, and `TrimGoCache` callers keep their behavior and JSON shapes. Boundary plans gain one advisory `gc review` step before `code refresh`.

## Limitations
`evolve gc review` logs write errors on record, signal, and inbox paths as warnings and exits 0 unless CLI flags are invalid.
