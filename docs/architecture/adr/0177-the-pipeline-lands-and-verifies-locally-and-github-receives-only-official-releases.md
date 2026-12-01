# ADR-0177: The pipeline lands and verifies locally, and GitHub receives only official releases

- **Status:** Proposed (2026-12-01). The operator decided the direction on 2026-11-30. This record proposes the design for review.
- **Plan:** [local-first-integration-2026-12](../../plans/local-first-integration-2026-12.md). **Design:** [local-first-integration](../local-first-integration.md). **Research:** the facts of plan section 2.
- **Amends (proposed):**
  - [ADR-0147](0147-the-wave-orchestrator-owns-integration-and-decides-when-the-wave-reaches-main.md): at `local`, decisions 6 and 7 use a local landing and the local floor, not a batch PR and its CI.
  - [ADR-0148](0148-docs-inbox-and-ci-changes-merge-in-a-window-and-code-merges-at-a-boundary-that-the-console-can-call-early.md): at `local`, a unit has no PR. The window and the boundary rules apply to the local landing.
- **Relates to:**
  - [ADR-0159](0159-the-loop-keeps-its-integration-train-and-takes-six-practices-from-the-2026-harness-projects.md): this record keeps the train. Its decision 12 is the reason that the console landing goes to `local` at once.
  - [ADR-0167](0167-shadow-stages-prove-themselves-on-chained-evidence.md): lane landings at `local` keep the shadow rule of T2b. The release PR gives the evidence for the console landing.
  - [ADR-0144](0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md): the local floor runs the package wall ratchet of CI with no change.
- **Evidence:**
  - Main CI run 46452474337: the macOS job was cancelled two times with no steps, and failed one time on the package wall ratchet. `main` was not green for more than two hours (plan F2.1).
  - 83 console PRs wait with records. All 86 of their commits are in the hub store (F2.3).
  - `required.yml` ran 109 times on PRs in 2.7 days, and 20 of 49 runs on `main` were red (F2.4).
  - A GitHub CI red holds the main-red stop of the local pipeline (F2.5).
  - Each landing path ends with a push to GitHub or a wait on GitHub CI (F2.6, F2.7).

## Context

Each console unit pushes a branch, opens a PR and runs the full GitHub CI. The train then opens a batch PR, runs the CI again and pushes `main` to GitHub. A lane pushes GitHub main directly. The code reads `origin/main` as "main" in 16 places. So a queue of macOS runners on GitHub sets the speed of each landing, and a GitHub red stops the local loop. The operator ruled on 2026-11-30: "Only when official release".

## Decision

1. The integration main is `refs/heads/main` of the hub store `.repo.git`.
2. GitHub main moves only at an official release.
3. The policy key `integration.main_source` selects `github` or `local`. Each reader of main asks one resolver.
4. At `local`, a landing composes, verifies on the local floor and fast-forwards the integration main.
5. The local landing keeps the order, the ejection, the split, the flake rerun and the move limit of the train.
6. At `local`, the train gets local adapters for its ports `Main`, `CI`, `MainCI` and `PRHost`.
7. The integration main moves only by `merge --ff-only` from the batch base, in the worktree that holds it.
8. One tier table holds the local floor, with the profiles `batch`, `boundary` and `release`.
9. Each GitHub CI job maps to a local tier, except the Go tests on Linux.
10. A test that fails only on Linux shows at the release PR.
11. At `local`, a red verdict record of the integration main opens the main-red stop.
12. At `local`, check-in step A6 reads the verdict record of the integration main, not GitHub CI.
13. A release goes through one release PR. GitHub main fast-forwards only to a tip that is green there.
14. The tag goes up after the fast-forward, and only for the tested commit.
15. A red release adds no tag and does not move GitHub main. Its fix lands locally first.
16. An inbox item lands through the local landing, with the inbox tiers. It opens no PR.
17. The 83 recorded PRs land locally. Each one closes at the release that puts its commits on GitHub main.
18. The console landing goes to `local` at once. Lane landings follow the shadow rule of T2b.
19. Until lanes support `local`, `evolve wave next` refuses to start at `local`.
20. The operator chooses the offsite copy of unreleased work.

## Consequences

- **Good:** a landing waits for no runner queue and makes no remote round trip. Its time is the time of the local floor.
- **Good:** GitHub main moves only to a tip that GitHub CI tested, so GitHub main stays green.
- **Good:** a GitHub outage does not stop the local loop. It stops only the release.
- **Bad:** a test that fails only on Linux shows late, at the release PR. The plan keeps a condition to add a Linux tier.
- **Bad:** between releases, landed work has one copy, on one disk. The operator chooses a control (plan Q1).
- **Bad:** the local floor runs on the shared host and competes with the lanes for CPU.
- **Bad:** lanes cannot run at `local` before slice S3 of the plan. The plan gives the options (plan Q3).

We revisit decision 18 if a release PR is red for a cause that the local floor covers. We revisit decision 10 if two releases are red for a cause that only Linux shows.

## Rejected

- **A local bare repository with the name `origin`.** The lane code stays, but `origin` then changes its meaning through host configuration that the repository does not hold. The `gh` calls still need new adapters (plan section 4, design B).
- **Keep GitHub and drop CI on PRs.** Each landing still pushes GitHub main, so the macOS queue stays on the path of `main` (design C).
- **Keep GitHub and add a self-hosted runner on the host.** The runner competes with the lanes for 14 cores, and PRs and pushes stay (design D).
- **A shadow stage for the console landing.** A shadow needs a GitHub verdict for each local verdict, and that is the cost that the operator ruled out.
