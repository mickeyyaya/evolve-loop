# internal/gateregistry

## Purpose

`internal/gateregistry` lists each gate that has a typed entry, and each pack pattern that has none. The design is in [gate-contract.md](../gate-contract.md) section 6.

## Design

- `Entries` returns a fresh table of eight entries: `testdup-ratchet`, `size-ratchet`, `raw-git-ratchet`, `empty-tests`, `named-tests`, `repo-contract-floor`, `unit-test-floor` and `cover-changed-floor`. Each is at `enforce`.
- The three floor entries have the kind `phase-floor`. Each runs a `core.FloorJudge` through `core.FloorEntryRun`. The judge and the build floor call the same check function.
- One `floorSpec` value gives the name, the files, the judge and the verified lists of a floor entry. The subject of each is `go/`.
- `Input.Base` is the base commit of a floor entry. A failed read of the tree or of the base is an error. A lane-only red is a red.
- `Unregistered` returns the 15 pack patterns that no entry covers. The set may only shrink.
- The run function of each ratchet entry joins `go` to `Input.Root`. A floor entry gives `Input.Root` to `core` as the worktree, and `core` finds the module.
- Each run function has a read step and a judge step.
- An error of the read step returns an error and no verdict. A red of the judge step returns a `Verdict` with reds and no error.
- The note of `rawgitratchet.BoundTestFiles` goes to `Notes`.

## Invariants

- No pipeline package imports this package in G1. It imports `core` and `phases/ship` for the floor entries. Its tests and the later parity harness read it.
- A gate package never imports this package. This package never imports `repocontract` outside a test file.
- The real-tree test of each seed gate calls its run function from an external test package.
- The tests of this package that read the tree are in `repocontract.TreeReadingTests()`.

## Stage entries (K1a)

- `StageEntries` returns one `stage-feature` entry for each stage key of the typed policy schema (43 keys). Each entry has a `Shadow` descriptor and no seed `Stage`. `Entries` stays unchanged, so the real-tree gate tests never run a stage entry.
- A seed table `stageSeeds` holds the data: the key, the signal code, the emit site, the decision fields and the closure. The policy subtree is the key without its last segment, and a test pins it. A test pins the populated seed rows and the copy of their slices. The signal codes that exist as constants (`core.CodeLadderDecision`, `ship.CodeHoldShadow`) are referenced, not repeated. `Decide`, `Enforce` and `Score` are nil; K1b wires them.
- An emit site is `gatecontract.EmitSite{Path, Func, Ref}`. A function value cannot name an unexported function of another package. So the test parses the file and checks four facts:
  - The function exists in a non-test file.
  - A non-test file of the same directory calls it.
  - It uses `Ref`.
  - It holds each decision field as a string literal.

  This differs from the design text, which names function values: a string can break on a rename, and the call check closes the dead-code gap. K1b adds a runtime spy through the port.
- The conformance tests walk the policy struct by reflection, never the live `policy.json`. They fail for a `(key, rule)` pair that is not in the baseline of `stage_contract_ratchet.json`.
- The baseline lists 88 pairs: 41 `string-typed-stage` (the stage constants are not unified in this change), and the missing signals, unregistered codes and emit sites. `TestViolationBaselineOnlyShrinks` requires the count to equal `baseline_ceiling` of the ratchet file, rejects a duplicate and rejects a pair that is no longer a violation. A fix removes its pairs and lowers the ceiling. The ceiling is 87 today.
- Two spec keys have no stage field in the schema and no entry: the ship scan skip and `gates.main_red_stop`.
- The keys `gc.sentinel.hold.stage` and `gc.sentinel.release.stage` have seeds since 2026-11-21. Their signals are `HOST_WOULD_HOLD` and `HOST_WOULD_RELEASE`. Their closure is `internal/hostsentinel`. The seed test pins each row and checks that each pinned key has an entry.

## The stage contract ratchet (K4b)

- `stage_contract_ratchet.json` is embedded with `go:embed`. `StageRatchet` returns it as a `Ratchet`. The file holds `genesis_required`, `baseline_ceiling`, one `entries` row for each stage key and the `violations` baseline. The old `testdata/stage_violations.json` and the `baselineCeiling` constant are gone. The file is the one home of both.
- Each entry row holds the rules that the key meets, its signal, its decision fields, its emit sites and its `promotion` numbers. A rule that never ran for the key is not listed. A key with no signal does not meet the four signal rules.
- `TestRegistryRatchet` fails when the registry has no entry for a listed key. It also fails when a listed rule no longer holds, or when the signal, a field or an emit site is gone. It fails too when a number moves the wrong way.
- `MaxEscapes`, `MaxFalseStops` and `MaxFalseStopPct` may only fall. `MinDecisions` and `WindowCycles` may only rise. A tighter number or a new entry passes.
- The test counts the rows, so a new entry needs its row in the same change.
- `TestGenesisRequiredIsOneWay` pins `genesis_required` against a floor in the test. The value may go from false to true and never back. The operator raises the floor and the file in one change.
- The ratchet file and its tests are on the protected surface (the `gateregistry` row of the manifest). A lane cannot weaken them.
- The key `fleet.orchestrator.continuous.stage` has a seed since throughput T5a slice S1. Its signal is `LOOP_ORCH_ROTATION`. The emit site is `recordRotation` in `internal/orchestrator/rotation.go`. Its closure is `internal/poolrotation`. The ratchet gains one entry that meets all seven rules, with promotion numbers of 0 that slice S3 sets. `baseline_ceiling` does not change.
- The key `resume.identity.stage` has a seed since W2.2. Its signal is `CYCLE_RESUME_IDENTITY_SHADOW`. The emit site is `emitResumeIdentityShadow` in `internal/core/resume_identity.go`. Its closure is `internal/cycleidentity`. The seed test pins the row.
- The seed type has the field `promotion` (10x T2a). `entry()` copies it into `Shadow.Promotion`. The key `gates.identical_rebase.stage` is the first row that sets it: `MinDecisions` 70 and zero for each other number.
- The key `gates.identical_rebase.stage` has the signal `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW`. The emit site is `emitIdenticalRebaseShadow` in `internal/core/identity_carry_forward.go`. The closure is `internal/treeidentity`.
- The ratchet row of that key holds the same numbers, so a lane cannot lower them. Pinned by `TestStageEntries_TheIdenticalRebaseEntryCarriesItsPromotion`.
