# Recovery of `latency-wave-breach-from-wave-167` in cycle 2757

- **Kind:** a recovery retrospective. The host wrote it from the committed cycle dossiers.
- **Item:** `latency-wave-breach-from-wave-167`. **Shipped:** cycle 2757, commit `766aa73a`.
- **Failed tries:** 2, since the last pass of the item.

## Tries

| Cycle | Verdict | Class | Fingerprint | First reason | Mark |
|---|---|---|---|---|---|
| 2710 | FAIL | `gate-block` | `ship\|gate-block\|bcdc57b3b4a9` | `phase ship: ship repo-contract gate: [REPO_CONTRACT_GATE/precondition @atomic-ship] repo-contract importer backstop (the packages that import what this ship changes) RED in the lane worktree (signal:` |  |
| 2729 | FAIL | `gate-block` | `ship\|gate-block\|10c25820ff6c` | `phase ship: ship repo-contract gate: [REPO_CONTRACT_GATE/precondition @atomic-ship] repo-contract fixed scanner pack (phasespec, profiles, phasecoherence, routingtest, rawgitratchet, sizeratchet, test` |  |
| 2757 | PASS | — | — | commit `766aa73a` | |

The mark "infrastructure?" shows the class `infra-error` or `unknown`. Such a failure can come from the host, not from the item.

## Difference

The host compares the last failed try (cycle 2729) with the passed try (cycle 2757).

- Phases in the last failed try only: `retro`.
- No phase changed its model.
- The passed try used no ladder rung above `R0`.
- The 2 failed tries have 2 fingerprints.

## Lesson

The item `latency-wave-breach-from-wave-167` failed in 2 tries with the classes `gate-block`. Cycle 2757 shipped it. Before a new try of a similar item, read the difference above.

## Judgment

The host states only the facts. Write the reason for the pass here.
