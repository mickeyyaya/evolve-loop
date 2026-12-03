# Build Explanation — Cycle 2745

## Build Binding
- Cycle: 2745
- Base SHA: 49123fc42c66d8c39d67b22272131283330445fd

## Summary
The S3 spec now assigns the ship half of `S3-T9` (`TestMovedMainAtLocalRebasesWithoutFetch` and any `landing/push.go` guard) to slice `S3g`. Slice `S3c` keeps the proof half. The document deliverable under `solutions/local-first-s3-t9-ship-half-has-no-slice/` records three candidate slice-ownership options and recommends `S3g`.

## Rationale
Slices `S3a` through `S3f` are all recorded as built on 2026-12-01 and 2026-12-02 in `docs/architecture/local-first-s3.md`, yet `S3-T9` still listed only `S3c` (proof half only). Because `go/internal/phases/ship/landing/push.go` is a protected path, triage narrowed this cycle to the spec edit and deferred the test and code guard to the console. Adding `S3g` gives the open ship half an explicit owner without reopening any closed slice.

## Changed Areas
- `docs/architecture/local-first-s3.md` — updates the status header, section 8 (`S3-T9`), and section 9 (`S3c`, `S3g`, closing note) so `S3g` owns the ship half of `S3-T9`.
- `solutions/local-first-s3-t9-ship-half-has-no-slice/assumptions-and-evidence.md` — records verified assumptions (`A1`–`A3`) and evidence (`E1`–`E6`) from the spec, triage report, eval, and codebase.
- `solutions/local-first-s3-t9-ship-half-has-no-slice/options/1-add-new-slice-s3g.md` — specifies the winning option of adding slice `S3g` for the open console work.
- `solutions/local-first-s3-t9-ship-half-has-no-slice/options/2-reopen-slice-s3b-for-ship-half.md` — specifies the alternative of reopening `S3b` (`HubTarget` and `landing/push.go`).
- `solutions/local-first-s3-t9-ship-half-has-no-slice/options/3-assign-ship-half-to-s3f.md` — specifies the alternative of reopening `S3f` (wave journey and real-git check).
- `solutions/local-first-s3-t9-ship-half-has-no-slice/recommendation.md` — compares all three options against the eval and slice-status criteria and recommends Option 1 (`S3g`).

## Design Decisions
Adding `S3g` beats reopening `S3b` or `S3f`. It keeps the dated build records of `S3a`–`S3f` true and isolates console-only protected work.

## Verification
All three shell graders in `.evolve/evals/local-first-s3-t9-ship-half-has-no-slice.md`, `evolve solution check local-first-s3-t9-ship-half-has-no-slice`, and `evolve docs ste-lint --strict` pass on the edited spec.

## Compatibility
Existing slice identifiers `S3a` through `S3f`, their test mappings, and the historical 2026-12-01 snapshot table in section 10 remain unchanged.

## Limitations
Triage deferred acceptance criterion 2 (`TestMovedMainAtLocalRebasesWithoutFetch` and any `landing/push.go` fetch guard) to the console because `landing/push.go` is protected. `S3g` stays open until that console change lands.
