# Recovery of `split-cmd-evolve-gccmd` in cycle 2688

- **Kind:** a recovery retrospective. The host wrote it from the committed cycle dossiers.
- **Item:** `split-cmd-evolve-gccmd`. **Shipped:** cycle 2688, commit `41079144`.
- **Failed tries:** 2, since the last pass of the item.

## Tries

| Cycle | Verdict | Class | Fingerprint | First reason | Mark |
|---|---|---|---|---|---|
| 2628 | FAIL | `gate-block` | `build\|gate-block\|e28dd941b884` | `review gate: phase "build" deliverable rejected after 1 correction(s): build handoff floor: 3 deterministic check failure(s) — fix these exactly before handoff: the tests of the changed packages fai` |  |
| 2669 | FAIL | — | — | — |  |
| 2688 | PASS | — | — | commit `41079144` | |

The mark "infrastructure?" shows the class `infra-error` or `unknown`. Such a failure can come from the host, not from the item.

## Difference

The host compares the last failed try (cycle 2669) with the passed try (cycle 2688).

- Phases in the last failed try only: `cleanup-sweep` and `debugger`.
- No phase changed its model.
- The passed try used no ladder rung above `R0`.
- The 2 failed tries have 1 fingerprint.

## Lesson

The item `split-cmd-evolve-gccmd` failed in 2 tries with the classes `gate-block`. Cycle 2688 shipped it. Before a new try of a similar item, read the difference above.

## Judgment

The host states only the facts. Write the reason for the pass here.
