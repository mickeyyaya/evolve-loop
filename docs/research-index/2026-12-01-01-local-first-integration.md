## 2026-12-01 — Local-first integration: land and verify locally, push to GitHub only at a release

| Document | What it records |
|---|---|
| [plans/local-first-integration-2026-12.md](plans/local-first-integration-2026-12.md) | The plan for the operator decision of 2026-11-30, "Only when official release". It holds 17 facts with their commands and files, and it scores four designs. A local integration ref with local adapters wins with 21 of 25. It gives 26 decisions, the slices S1 to S6 with the first slice in detail, the red-first tests and four operator questions. |
| [architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md](architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md) | ADR-0177, Proposed. It gives 20 decision rules, the good and bad consequences, and the rejected options. |
| [architecture/local-first-integration.md](architecture/local-first-integration.md) | The spec of record. It defines the integration main, the 16 readers of `origin/main` and the local landing. It maps each CI job to a local command and names the Linux gap. It also gives the main state at `local`, the release push, the inbox publish, the 83 open PRs, the offsite copy and T2b. |
