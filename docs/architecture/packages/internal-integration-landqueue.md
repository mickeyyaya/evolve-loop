# internal/integration/landqueue

> Spec: [throughput-t2b](../throughput-t2b.md) §5.2 and §9 (slice S1). Parent package: [internal-integration](internal-integration.md).

## Purpose

`landqueue` holds the state of the landing queue of one pool. The pool wave record embeds the state, so the hash chain seals it with the record.

The package is a leaf. It imports the standard library only, and no LLM reads or writes it (decision BP1). A test guards the import graph (`TestImportGraph_TheQueueImportsNoPackageOfThisModule`). Slice S3 adds the decider to this package, so its version changes only when the decider changes (BP2).

## Design

| Type | Holds |
|---|---|
| `Verify` | One verify of a composed tree: its id, role, members, tip, tree, run id, decider version, times, outcome and the promotion flag. |
| `Ejection` | A member that the queue ejected, and the verify that it ejected the member on. `PoolMeasureOf` counts the ejected members from it. |
| `State` | The verifies, the ejections, the red streak of each member and the shadow head. |

- The roles are `main`, `probe`, `rerun` and `base`. The outcomes are `open`, `green`, `red`, `main_red`, `host_failure`, `unfinished` and `carried`. The scores are `correct`, `false_ejection`, `escape` and `unscored`. `ValidScore` accepts these and the empty score.
- `State.Validate` takes a member test from the caller, so the package does not import the record. It refuses these cases: an empty or repeated id, an unknown role or outcome, and a verify that ends before it starts. It also refuses a member outside the pool, an ejection that names no verify and a negative streak.
- Slice S1 writes no queue state. The queue state is read only: `PoolMeasureOf` reads it for the bar of the rollout gate.
- Go 1.23 has no `omitzero`, so the three times of a verify always print. `WaveRecord.Queue` is a pointer, so a record with no queue keeps its bytes.

## Tests

`state_test.go` pins each refusal of `Validate` and the words of the vocabulary. `importgraph_test.go` guards the leaf rule. The package is at 100% statement coverage and is enrolled in `go/.apicover-enforce`.
