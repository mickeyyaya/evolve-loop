---
schema: incident-record/1
id: 2026-12-01-the-go-build-cache-trim-spared-every-entry
title: "The go build cache trim spared every entry on a busy host, and the cache reached 136 GiB"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: [gc-go-cache-trim-fails-closed-under-load]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The go build cache trim spared every entry on a busy host, and the cache reached 136 GiB

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

## Trigger and level

- **Trigger:** on 2026-12-01 free disk fell from 44 GiB to 20 GiB in about two hours while local floors ran. The go build cache held 136 GiB, about 12 hours after a full clean.
- **Impact:** the host came close to a full disk. The console reclaimed space by hand.
- **Level:** record. The trim that the loop relies on removed nothing, and a hand trim was needed.

## Timeline

| Time (2026-12-01) | Event | Evidence |
|---|---|---|
| before the incident | A full clean left the go build cache empty. | the item summary |
| about 12 hours later | The cache held 136 GiB. Free disk fell from 44 GiB to 20 GiB in about two hours. | `df` readings in the item summary |
| during triage | `evolve gc --only cache --dry-run` printed, for each entry, `spared ... liveness unknown: list open paths: context deadline exceeded`. | the dry-run output below |
| during triage | The console removed the entries unused for 6 hours or more with an age-only trim. Free disk went from 20 GiB to 87 GiB (67 GiB reclaimed). | the item summary |

## Key logs

Source: `evolve gc --only cache --dry-run`, as the item summary quotes it, trimmed.

```text
spared <entry>: liveness unknown: list open paths: context deadline exceeded
```

## Root cause and contributing factors

- `ListOpenPaths` in `go/internal/gc/openpaths.go` runs `lsof -n -P -u <uid> -F n` for the whole user. On a loaded host it does not finish inside its context.
- The cache trim in `go/internal/gc/gocache.go` sent every candidate through the holder check. A failed check made `sparedByHolder` spare the entry, so the trim failed closed and removed nothing.
- The holder check added no safety. The go command refreshes the mtime of an entry older than one hour each time it uses the entry. An entry whose mtime is older than `GoCacheInUseWindow` is in use by no build.
- Contributing factor: with a 24-hour `gc.go_cache_ttl_hours`, the age rule matched 0 bytes while 62.4 GiB had been unused for more than 6 hours. The size cap (20 GB default) is the rule that holds a fast-growing cache, and it went through the same failing check.

## Analysis

- A liveness probe that fails closed turns a slow host into a trim that does nothing, which is the case where the trim matters most.
- Deleting a cache entry that a process has mapped is safe, because the process keeps its open inode. The only race is the lookup at the instant of removal, which the re-check of the mtime before each removal covers.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Age-only trim by hand (entries unused for 6 hours or more) | Reclaimed 67 GiB | Only as the immediate recovery |
| Raise the `lsof` timeout | Moves the limit; the call still lists the whole user | No |
| Scope `lsof` to the candidate paths | Slow per entry, and it adds a check that the mtime rule already makes | No |
| Decide by mtime alone for entries older than the in-use window | No process call, so a busy host cannot block the trim | Yes |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- `TrimGoCache` and the `gocache` check of `evolve gc check` no longer ask for holders. The pipeline temp sweep keeps `SparingHeld`.
- Item `gc-go-cache-trim-fails-closed-under-load` carries the change. Its red-first tests are `TestGCGoCache_TrimsExecutableDirsWithRemoveAllAndNeverStartsLsof`, `TestMidWave_LeavesLiveResourcesInPlace` and `TestMidWave_RunsOnlyCacheScope`. They fail on the old wiring, because the old command started lsof for the cache. `TestTrimGoCache_AnEntryOlderThanTheInUseWindowIsTrimmedByItsUseTimeAlone` and `TestTrimGoCache_AnEntryInsideTheInUseWindowIsNeverRemoved` pass before and after the change. They keep the rule.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- Open. A later `evolve gc --only cache` on a loaded host must report removed bytes.

## Lessons

- A safety check that fails closed must not guard a cleanup that the host needs most when it is loaded.
- Do not add a second liveness belief when the data already proves it. The mtime rule of the go command is the proof, and the trim now uses only it.
