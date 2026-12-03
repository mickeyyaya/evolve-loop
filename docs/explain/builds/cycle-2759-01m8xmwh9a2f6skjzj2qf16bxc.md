# Build Explanation — Cycle 2759

## Build Binding
- Cycle: 2759
- Base SHA: d5dcd549bb7c6d081c21e9da9baa95d27e41053a

## Summary
The `issue-record` skill now defines all five record statuses (`open`, `fixed`, `verified`, `reopened`, `unverifiable`), and `incidentkb` ties `fixed` and `verified` to their evidence. A `fixed` record requires at least one PR or commit, and a `verified` record requires at least `effectiveness.checks` results.

## Rationale
Without status-to-evidence checks, a record can claim `fixed` without a landed change or `verified` before its checks finish. Adding `commits` and `actions[].commit` lets records that landed by local branch commit satisfy the check without a GitHub PR number.

## Changed Areas
- `go/internal/incidentkb/types.go` — adds `Commits` to `Record` and `Commit` to `Action` so frontmatter can name landed commits directly.
- `go/internal/incidentkb/yaml.go` — decodes `commits` on records and `commit` on action items in YAML frontmatter.
- `go/internal/incidentkb/render.go` — displays an action's `Commit` in the Actions table when `PR` is zero.
- `go/internal/incidentkb/check.go` — adds `validateStatusEvidence` in `CheckBytes` to refuse `fixed` records with no PR or commit and `verified` records with fewer results than `effectiveness.checks`.
- `skills/issue-record/SKILL.md` — adds the `## Record statuses` table defining all five statuses and their requirements in ASD-STE100 text.
- `docs/architecture/packages/internal-incidentkb.md` — documents the `fixed` and `verified` status checks in the package specification.
- `docs/incidents/2026-11-29-a-gc-check-test-called-the-real-github.md` — backfills `prs: [1940]` from the landed PR.
- `docs/incidents/2026-11-29-a-gc-floor-test-read-the-host-go-build-cache.md` — backfills `prs: [1929]` from the landed PR.
- `docs/incidents/2026-12-01-a-hand-merge-left-the-research-index-stale-and-the-t1b-gate-failed.md` — backfills `commits: [f522773689]` from the landed fix commit.
- `docs/incidents/2026-12-01-local-batches-4-and-5-failed-to-land-s1c-1-on-a-loaded-host.md` — backfills `commits: [198cdf1545]` from the landed T1a commit.
- `docs/incidents/2026-12-01-the-first-local-batch-refused-on-a-flaky-base.md` — backfills `commits: [378204b3ec]` from the landed `evolve integration rerun` commit.
- `docs/incidents/2026-12-01-the-local-batch-tested-each-record-as-a-layer.md` — backfills `commits: [9b5a74829c]` from the landed S1c-1 commit.
- `docs/incidents/2026-12-02-the-boot-refresh-parsed-the-policy-before-the-rebuild.md` — backfills `commits: [0c71f30de5]` from the landed S3c commit.

## Design Decisions
Status evidence rules run in `CheckBytes` (`validateStatusEvidence`) rather than `validateFrontmatter`. `Render` and `RenderFor` call `validateFrontmatter` and must still render draft records before `Check` inspects them. Accepting PRs or commits from top-level `prs`/`commits` or per-action `pr`/`commit` avoids duplicate entries across frontmatter fields.

## Verification
Unit tests in `go/internal/incidentkb` and dependent packages verify the checks. `ste-lint --strict` and the `acs` suites for cycles 2759 and 2530 also pass.

## Compatibility
Existing `incident-record/1` records stay valid without schema changes; `commits` and `actions[].commit` are optional keys, and legacy records before `LegacyCutoff` stay exempt.

## Limitations
`CheckBytes` verifies that `prs` or `commits` holds a non-zero PR or non-empty commit string. It does not run `git` or GitHub commands to check reachability or merge state, keeping `internal/incidentkb` a leaf package.
