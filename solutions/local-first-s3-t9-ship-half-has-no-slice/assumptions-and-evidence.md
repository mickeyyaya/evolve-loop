# S3-T9 ship half slice owner — assumptions and evidence

Every claim in the options and recommendation cites an entry here: `A<n>` for an assumption, `E<n>` for evidence.
The worktree base for cycle 2745 is commit `49123fc42c66d8c39d67b22272131283330445fd`.

## Assumptions

- **A1** — Triage marked cycle 2745 as `deliverable_kind: document` and deferred acceptance 2 (`TestMovedMainAtLocalRebasesWithoutFetch`) because `go/internal/phases/ship/landing/push.go` is a protected path that only the console edits. Source: `.evolve/runs/cycle-2745/triage-report.md:5-18`.
- **A2** — A new slice `S3g` keeps the dated records (`2026-12-01`, `2026-12-02`) of `S3a`–`S3f` intact. Downstream wave readiness notes stay valid. Source: `docs/architecture/local-first-s3.md:7-11,659-664,711`.
- **A3** — A spec-only update to `docs/architecture/local-first-s3.md` plus this solution directory takes 1 cycle with 0 Go changes and 0 protected-path edits. Source: `.evolve/runs/cycle-2745/triage-report.md:10,24` and `go/internal/core/solution_floor.go:22-40`.

## Evidence

- **E1** — `docs/architecture/local-first-s3.md:9` notes that `S3c` is built (`2026-12-02`), `S3-T9` covers only the proof step (`TestMovedMainAtLocalRunsNoProofAgainstOrigin`), and its ship half stays open.
- **E2** — `docs/architecture/local-first-s3.md:549` assigns `S3-T9` (`TestMovedMainAtLocalRebasesWithoutFetch`, packages `phases/ship`, `core`) to `S3c` alone and cites `push.go:233` and `mainsync.go:40`.
- **E3** — `docs/architecture/local-first-s3.md:659-664` marks `S3a`–`S3f` as built (`2026-12-01` and `2026-12-02`). Line `668` assigns the real-git check to a later slice (`S3e` or `S3f`).
- **E4** — `go/internal/mainsync/mainsync.go:47-49` returns `OutcomeCurrent` at `local` with no fetch, pinned by `TestRun_AtLocalIsCurrentAndRunsNoRemoteCommand`. `go/internal/core/landed_main_local_test.go:27-40` holds `TestMovedMainAtLocalRunsNoProofAgainstOrigin`.
- **E5** — `go/internal/phases/ship/landing/target.go:46-71` implements `HubTarget.Publish` with no call to `Landing.Push` (`go/internal/phases/ship/landing/push.go:66-85,235-250`), and `go/` has 0 matches for `TestMovedMainAtLocalRebasesWithoutFetch`.
- **E6** — `.evolve/evals/local-first-s3-t9-ship-half-has-no-slice.md:1-12` checks 3 conditions: `S3-T9` names at least 2 slices (`S3[a-z]`), a non-`S3c` row in section 9 (`S3[abdefg-z]`) lists `S3-T9`, and `S3c` keeps `S3-T9`.
