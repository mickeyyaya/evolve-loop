# internal/poolrotation

## Purpose

`internal/poolrotation` decides, at the close of a pool, if the next pool can start while the closed pool still runs. It holds three pure parts: `CloseOf`, `Tracker` and `Decide`. It imports no package of this module. The design is [throughput-t5a](../throughput-t5a.md). Slice S1 only records the decision. No admission changes.

## Design

- **`CloseOf`.** It maps four flags (`SystemHalt`, `Held`, `Stopped`, `Capped`) to one `Close`. The order is `system_halt`, `disk_floor`, `operator_stop`, `run_cap`. `""` means that no flag holds. `internal/orchestrator` calls it in `idleCause`, so the order has one home.
- **`Tracker`.** `Observe(kind, close)` returns a new `Tracker` and `true` for the first free transition (`idle` or `held`) that has a close after the pool was open. A `launched` or `backfilled` transition opens the pool again, and so does a free transition with no close. Any other kind changes nothing. The kind is the string of `fleet.PoolTransitionKind`, and the package declares the words as constants. So the closure of the stage key holds the whole map, and `internal/orchestrator` pins that each word equals its `fleet` kind.
- **`Decide`.** `Decide(Input)` applies five rules in order. The first match decides.
  1. `stop`: the close is not `run_cap`. Drain.
  2. `no_free_slot`: `Width` minus `Live` is 0 or less. Drain.
  3. `integration_not_enforce`: the integration stage of the closed pool is not `enforce`. Drain.
  4. `first_enforce_pool`: the closed pool is the first enforce pool of T2b. Drain.
  5. `run_cap`: each other case. Rotate, with `Free` equal to `Width` minus `Live`.
- **One home of the decision.** Only this package builds a `Decision`. `TestNoDecisionBuiltOutsideTheDecider` walks the module root and fails on a literal, a `var` or a `new` of the type in any other non-test file.

## Invariants

- **The package is a leaf.** Pinned by `TestPoolrotationImportsNoPackageOfTheModule`.
- **Only a run-cap close can rotate.** Pinned by `TestDecide_OnlyARunCapCloseCanRotate`.
- **`Free` never exceeds the width and never goes below 0.** Pinned by `TestDecide_FreeIsTheWidthMinusTheLiveSum` and `TestDecide_FreeNeverExceedsTheWidthAndNeverGoesBelowZero`.
- **The rules keep their order.** Pinned by `TestDecide_StopComesBeforeNoFreeSlot`, `TestDecide_NoFreeSlotComesBeforeTheIntegrationRules` and `TestDecide_BothInputsNameTheIntegrationRule`.
- **The close order is the idle-cause order.** Pinned by `TestCloseOf_FollowsTheOrderOfTheIdleCause`.
- **A pool that opens again records its next close.** Pinned by `TestTracker_APoolThatOpensAgainRecordsTheNextClose`.
- **`Observe` never changes its receiver.** Pinned by `TestTracker_ADecisionDoesNotChangeTheReceiver`.

## Findings

- The decision version of the key `fleet.orchestrator.continuous.stage` hashes this package. A change of a rule or of a word restarts the evidence count. That is why the kind words and the close order live here and not in `internal/orchestrator`.
- Rule 2 cannot fire for one pool, because an idle transition comes only below the width. It is a defensive rule until slice S4, when `Live` counts both pools.
