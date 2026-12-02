# internal/experiment

> Spec of record: [loop-eval.md](../loop-eval.md) section 4 (the experiments table). Decision: [ADR-0179](../adr/0179-the-loop-is-judged-by-an-eval-that-measures-each-change-at-the-layer-where-it-acts.md). Plan row: [loop-eval-2026-12.md](../../plans/loop-eval-2026-12.md), slice P0b. Schema and checks: [internal-policy.md](internal-policy.md#the-experiments-table).

## Purpose

`internal/experiment` gives each unit its arm in each live experiment. It also resolves the policy of the unit: the base policy with the variant map of its arms laid over it. The loop eval needs this, because no other code gives a change to some units and not to others.

## Design

- **`Assign`.** `Assign(row, unitID)` is a pure function. It hashes the experiment id and the unit id with SHA-256. It maps the first 53 bits of the hash to a number in [0, 1). The arm is the first variant whose running share of `allocation` is above that number.
  - A variant with weight 0 is never drawn.
  - `TestAssign_HashesTheExperimentIDThenTheUnitIDWithSHA256` pins the hash input.
- **No environment, no clock, no I/O.** The package imports neither `os` nor `time`. `TestAssign_ReadsNoEnvironmentAndNoClock` parses the imports of each source file and fails on a banned one. The same unit and the same row always give the same arm, on any host and at any time.
- **No allocation, no draw.** `Assign` returns `ErrNoAllocation` in three cases: no weights, weights that sum to 0, or a count of weights that differs from the count of variants. A duet has no `allocation`, because each unit runs both arms ([loop-eval.md](../loop-eval.md#52-duet-class-b-deterministic-gates)). The duet comes with slice P2b.
- **`Resolve`.** `Resolve(base, unit, unitID)` draws one arm for each live row whose `unit` is the given unit and whose design is not a duet. It lays the variant map of each arm over the base policy and returns the arms, the resolved policy and the config hash. A key of a variant map is a dotted path, for example `cover_changed.single_run`. The resolved policy has no `experiments` table. A value that does not fit its key is an error, not a skipped key.
- **Independent draws.** Each row draws its arm on its own, so several experiments share the same cycles as a factorial design. The policy check refuses two live rows that set one key, or two keys of which one holds the other, so the overlays never meet.
- **A fixed order.** `Resolve` lays the keys of a variant map in sorted order. It deep-copies each value first, so the variant map of the caller is never changed (`TestResolve_ACallersVariantMapIsNeverChanged`). The same row and unit always give one config hash (`TestResolve_TheSameRowAndUnitAlwaysGiveOneConfigHash`).
- **A strict decode.** The overlaid document passes `policy.Parse`, so a nested field that the policy does not know is refused (`TestResolve_ATypoInANestedFieldIsRefused`).
- **A removed row gives the base policy.** With no row, `Resolve` returns the base policy unchanged and the hash of the base policy (`TestExperimentsTable_ARemovedRowGivesTheBasePolicy`).
- **`ConfigHash`.** The hash is the SHA-256 of the resolved policy in canonical JSON. The policy is written as JSON, read back as a generic document and written again. Thus each object has sorted keys. A change of the field order of the Go struct does not change the hash (`TestConfigHash_IsTheHashOfTheCanonicalResolvedPolicy`).

## Wiring

- **The cycle.** `core.WithExperiments(policy, policyPath, sources)` wraps the storage of the orchestrator. `sources` is a `core.StampSources` with two injected readers: `Covariates` and `HarnessVersion`.
  - The wrapper acts on the first write of the cycle state of a cycle. That write has a cycle id above 0 and no `config_hash`. The wrapper resolves the policy for the unit id `strconv.Itoa(cycleID)`.
  - It refuses a live row whose `unit` is `cycle`, with an error that names the open slice `eval-p0b2-arm-values-reach-each-phase`. No phase reads the arm values yet, so a record of an arm is false (`TestExperimentStorage_ALiveCycleRowIsRefusedUntilTheArmValuesReachThePhases`). Remove this refusal when the readers use the resolved policy.
  - It stamps `experiments` (each id with its arm) and `config_hash` into the run record `run.json`. With no cycle row, the stamp has no arm and the hash of the base policy.
  - In the same write, it stamps `harness_version` ([internal-harnessversion.md](internal-harnessversion.md)) and `covariates` (slice P0c). It reads each source once, at the first write. A later write never reads them again (`TestCycleStart_RecordsTheCovariatesBeforeTheFirstPhase`, `TestCovariates_TheLoadInsideTheCycleIsNeverRecorded`). A source that is not set writes no field. A harness version that cannot be computed fails the write (`TestRunRecord_AHarnessVersionThatCannotBeComputedFailsTheWrite`).
  - It registers the analysis fields of each row ([internal-policy.md](internal-policy.md#the-freeze-of-the-analysis-fields)).
  - It keeps the `StateUpdater` of the inner storage.
  - `TestRunRecord_CarriesTheConfigHashAndRegistersTheRows` pins the stamp. `TestExperiments_AreWiredIntoTheCycleOrchestrator` pins that `wireOrchestratorDeps` passes the option.
- **Why a wrapper.** The cycle-start code is on the protected surface and slice P0b has no approval to edit it. The wrapper sits in a new file of `internal/core` and needs no edit there. A later slice can move the call into `newCycleRun` and delete the wrapper.
- **The `llm-calls.ndjson` line.** `core.ExperimentStampFromWorkspace` reads `experiments` and `config_hash` from `run.json` of the workspace. The bridge copies both fields into each row it writes (`TestLLMCallRow_CarriesTheArmsAndTheConfigHash`). A workspace with no run record or no stamp gives a row with neither field. An unreadable or malformed run record prints a WARN and gives the same row.
- **`harness_version`.** The stamp reader also gives `harness_version` from the run record, and the bridge writes it on each row (`TestLLMCallRow_CarriesTheHarnessVersion`, `TestRunRecord_CarriesTheHarnessVersion`). A run record with no version gives a row with no version. No placeholder value is written.
- **The covariates.** The run record holds the covariates only. The row does not copy them. `cmd/evolve/experiments_wiring.go` builds the sources. It reads these values:
  - the load, from the OS reader of `internal/hostpressure`
  - the live width, from `.evolve/fleet-live-width.json`
  - the CLI version, from `.evolve/cli-versions.json`
  - the served model, from `bridgechain.ServedModel` for the routed build seat

  The triage size class has no source before scout, so it stays absent.

## Invariants

- The assignment reads only the row and the unit id.
- The package is on the protected surface as an `audit-verdict` entry from its first commit (`TestProtectedSurface_TheExperimentPackageIsAnAuditVerdictEntry`). A lane that can edit it can pick its own arm.
- The resolved policy never mutates the base policy (`TestResolve_TheArmOverlaysItsVariantMapOntoTheBasePolicy`).

## Limits

- **Phases that load the policy on their own.** A phase that calls `policy.Load` itself reads the base policy, not the resolved one. The orchestrator holds the base policy too. Only what `Resolve` returns carries the arm values. A later slice (item `eval-p0b2-arm-values-reach-each-phase`) moves each reader of a phase to the resolved policy of the cycle. Until then, a cycle refuses a live row with unit `cycle`.
- **The cost of the stamp read.** `core.ExperimentStampFromWorkspace` reads and parses `run.json` once for each model try. The file is small. A malformed record prints one WARN for each try. A cache for each workspace is not worth the extra state.
- **Units other than `cycle`.** The gate-run, landing and block units, and the duet, come with slice P2b.
