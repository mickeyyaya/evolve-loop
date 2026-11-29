# Build Explanation — Cycle 2708

## Build Binding
- Cycle: 2708
- Base SHA: 305f92c4e9daf9229d3c8fbd0efb8346658272cb

## Summary
The gc check registry now holds a `gocache` check. It lists each Go build cache entry that the trim takes or spares, with its rule, size and age.

## Rationale
The trim rule did not change. The new check reuses the existing list, split and cap code, so the preview and the real trim cannot drift apart.

## Changed Areas
- `go/internal/gc/check_gocache.go` — adds `GoCacheSource` and the `gocache` check. Scan lists entries. Apply calls `TrimGoCache`.
- `go/internal/gc/check.go` — adds the `GoCache` field to `CheckContext` and the check to `DefaultChecks`.
- `go/internal/gc/gocache.go` — splits the cap selection into `decideOverCap`, which also reports held and unknown entries. `selectOverCap` keeps its behavior.
- `go/internal/gc/check_gocache_test.go` — tests the empty source and the age listing.
- `go/internal/cli/gccmd/cmd_gc_check.go` — fills the source from `go env GOCACHE` and the live holder probe.

## Design Decisions
Apply reuses `TrimGoCache` for its mtime recheck, and it ignores the "spared" notes because a spared entry is not a failure. An empty source directory means the check is not configured, so it lists nothing.

## Verification
The nine ACS predicates of cycle 2708 pass. The existing gocache tests are byte-identical and pass.

## Compatibility
`selectOverCap` and `TrimGoCache` keep their signatures and results. `evolve gc check` gains one check.

## Limitations
Scan returns an error when a shard cannot be read. It does not list a partial result.
