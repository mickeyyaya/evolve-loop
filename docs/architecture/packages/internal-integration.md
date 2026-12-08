# go/internal/integration

The integration engine of the wave orchestrator ([ADR-0147](../adr/0147-the-wave-orchestrator-owns-integration-and-decides-when-the-wave-reaches-main.md), plan [wave-integration-2026-10](../../plans/wave-integration-2026-10.md), design [wave-orchestrator §15](../wave-orchestrator.md)).

## Purpose

The package holds the pure parts of the integration of a wave. A fleet lane delivers its cycle as a record. The orchestrator orders the records, composes them on one integration branch, tests the batch and moves `main` one time for the batch. This package holds the record, the landed identity, the order score, the flush policy and the compose engine. The CI side lives in the ship phase and the orchestrator.

## Design

- **The deliverable record (I0, decision D2).** `DeliverableRecord` holds the cycle, its commits with the patch-id of each, and the `base_sha`. It also holds the audit binding, the scope, the deps, the inbox rank and the risk class. `Validate` refuses a record with a missing field. `WriteRecord` and `ReadRecord` keep one JSON file for each cycle in `WaveDir`, at `RecordPath`. `ReadRecord` also refuses a record that does not validate.
- **The record schema (I0).** The schema is `evolve.deliverable/2`. A record of schema `evolve.deliverable/1` holds a patch-id of the default context width. `ReadRecord` refuses it. `FindRecordByCommit` skips a refused record without a signal, so the cycle reads as not delivered. The ancestry check answers first, and the cycle must be delivered again for the record path.
- **The wave directory (I0).** `WaveDir` is the one home of the directory layout `.evolve/waves/integration-<wave>/`. The ship phase writes into it, and `FindRecordByCommit` reads from it.
- **The ordering view (I0).** `DeliverableRecord.Deliverable` maps a record to the `Deliverable` of the order score and the flush policy.
- **The landed identity (I0).** A cycle is the cycle trailer (`CycleTrailer`) plus the patch-id of each of its commits, not a SHA. A compose gives each commit a new SHA, so an ancestry check alone misses a composed cycle. `HasCycleTrailer` reads the trailer of one commit message.
- **The repository port (I0).** `Repo` holds the directory and the `GitFunc` of one repository. `Repo.PatchID` gives the stable patch-id of a commit. It reads the diff with one context line (`-U1`). `git patch-id` ignores hunk line numbers, so the identity is the file name, the changed lines and one neighbor line on each side. A peer edit two lines away does not change it, and a peer edit next to a changed line is a merge conflict.
- **The landed check (I0).** `FindLanded` is a pure check: each commit of the record must match its own commit that carries the trailer. A landed commit satisfies one entry only. The trailer decides first, and the patch-id checks the recorded change. `Repo.LandedOnRef` gives the commits from `base_sha` to a ref to `FindLanded`. `FindRecordByCommit` finds the record that holds a commit SHA.
- **The batch (I2, decision D4).** `Batch` names one integration branch, `integration/w<wave>-b<index>`, with its base and its tip. `Repo.StartBatch` cuts the branch at the base with `git update-ref`. It does not check out a branch and it does not touch the work tree. The empty old value makes git refuse a branch that exists.
- **The compose engine (I2, decisions D4, D5 and D14).** `Composer` holds the repository, the stage, the gate and the overlap facts. `Composer.Compose` applies each commit of a record, in order, onto the batch tip. It uses `git merge-tree --write-tree` with the parent of the commit as the merge base, and then `git commit-tree`, so the compose needs no work tree. The compose passes `--attr-source=<tip>` to git, so the attributes of the tip decide a `merge=union` file in a bare clone too. Each step makes a commit with the batch tip as its parent, so the last step gives one commit for the cycle.
- **The regeneration port (C2, decisions D9 to D14, [plan section 12](../../plans/concurrent-edit-layout-2026-11.md)).** `Composer.Regen` is a `RegenFunc`: it takes the running tip, the conflicted tree and the conflicted paths, and it returns a tree. `cmd/evolve` wires it. `integration` must not import `core`, so the port is the seam.
  - `mergeTree` returns the conflicted tree too, because `git merge-tree --write-tree` prints the tree id first, also on a conflict. The conflicted tree holds every shard, so a generator that runs on it gives the exact aggregate.
  - `apply` reads the merged blob of each conflicted path with `git cat-file` and asks `derived.IsDerivedConflict`. It calls the port only when each path is a derived conflict and the port is not nil. A read error is not derived (`TestCompose_AnUnreadableBlobIsNotDerivedAndEjectsWithoutThePort`). When one side deletes the file, the merged blob has no conflict marker, so it is not derived either (`TestCompose_ADeletedAggregateIsNotDerivedAndEjectsWithoutThePort`). A mixed conflict never reaches the port.
  - A nil port, a mixed conflict or a port error ejects with the cause `conflict`. For a port error, the ejection holds the paths and the error. The tree of a failed regeneration never lands.
  - Each commit regenerates onto the running tip, so the second commit of a console PR sees the output of the first.
  - The port runs at `shadow` and at `enforce`, because it is part of the composition and not a gate.
  - The proof of a PR with at least one regenerated commit gets the regenerated paths as `Conflicted`. The proof names them in `Evidence.Derived` and fires the rule `derived`.
  - The batch test L2 builds its own `Composer` and keeps no port. At `enforce`, a PR that needs a regeneration still ejects there. This is an open follow-up.
  - Pinned by `TestCompose_TwoShardBranchesComposeWithNoEjectionAndTheAggregateKeepsShardOrder`, `TestCompose_AMixedConflictEjectsAndNeverCallsThePort`, `TestCompose_ADeletedAggregateIsNotDerivedAndEjectsWithoutThePort`, `TestCompose_ANilPortEjectsADerivedConflictAsBefore`, `TestCompose_ALaterCommitRegeneratesOntoTheRunningTip`, `TestCompose_APortErrorEjectsWithTheCauseConflictAndNamesTheError`, `TestCompose_BothStagesRegenerate` and `TestCompose_ARegeneratedCommitRecordsTheDerivedMergeInTheProof`.
- **The composed message (I2).** The subject is `evolve-cycle <N>: integrate`. The trailers are `Evolve-Cycle`, `Evolve-Artifact-SHA256` (the audit artifact) and `Evolve-Audit-Tree` (the tree that the audit saw). `evidence.KeyAuditTree` is the new key, and `evidence.Trailer.AuditTree` holds its value. So `evidence.Trailer.Build` writes the three trailers, and `evidence.Parse` reads them back. The trailer format has one home.
- **The tier (I2).** `Composer` gives the paths of the compose and the paths that the batch holds since its base to `overlap.Prove`. The merge class is `clean`. A regenerated commit shows in the proof through the rule `derived` (the regeneration port below). Without the overlap facts, or without the catalogs, the tier is `T3` with the rule `unknown`. `overlap.Prove` needs the catalogs, and `T3` runs the full gates of a tier.
- **The gate and the stage (I2).** `Gate` takes the composed tip and its tier. At `enforce`, `Compose` calls the gate after a clean compose. At `shadow`, `Compose` makes the textual compose only and calls no gate (§15 Stage). The compose then moves the branch with `update-ref` from the old tip. So a writer that moved the branch first makes the compose fail.
- **The ejection (I2, decision D6).** A textual conflict or a red gate gives an `*Ejection` error with the cycle, the cause (`conflict` or `gate`) and the conflicted paths. It also holds the diff from the batch base to the tip that the deliverable met. A conflict ejects before the gate, so a conflict runs no gate. A git failure is a plain error and not an ejection.
- **The prefix check (I2, decision D16 L1).** `Composer.PrefixCheck` goes through the records in order. It puts each record on the tip of the records that landed before it. A record that ejects does not move the tip. The check moves the branch one time, to the tip of the landed records.
- **The batch test L2 (I3b, decisions D16 and D17).** `BatchTest.Check` runs after the L1 prefix check. It first checks the composer, so an unknown stage is an error. It acts only at `enforce`. At `shadow` it returns an empty result and calls no seam. At `enforce` it refuses a `BatchTest` that has a nil seam.
- **The stage rule (I3b).** It composes each prefix with the textual compose only. L1 ran the gates on the L1 prefixes. After an L2 ejection, the landed tree is not an L1 prefix, so it relies on L2 and L3 until the repo-contract pack joins L2. It never moves the batch branch.
- **The culprit search (I3b).** It always starts from the batch base, also when the batch holds the moved L1 tip, so each prefix is a real prefix. It uses the same loop as `PrefixCheck`: it tries the prefixes A, A+B and A+B+C, and each prefix is composed one time. A red deliverable is ejected and does not move the tip. Each landed tree was tested by the loop, so no second test of the landed set follows. A failed git call or a failed seam returns an error at once.
- **The layer (I3b).** For one prefix tip, `BatchTest` finds the affected set and runs the tests of each package. It also runs the acceptance predicates of every deliverable in the prefix on the combined tree. So two deliverables that pass alone can fail together. The first red prefix ejects its last deliverable with the cause `batch` (`CauseBatch`).
- **The batch ejection (I3b).** That ejection holds the diff from the batch base to the tip that the deliverable met. For this cause, `Ejection.Paths` holds the red package patterns and the red predicate names, not file paths. I3 decides the final name of the field. A textual conflict keeps the cause `conflict`.
- **The head CI (cycle 2565).** `Train.Plan` asks `Train.HeadCI` for the verdict of the CI run of each open PR head. A red verdict, a head with no run and a cancelled run eject the PR with the cause `head ci` (`CauseHeadCI`). A run that is not complete keeps the PR out of the batch and does not eject it. Any other `gh` failure stops the plan. The batch command sets `HeadCI` to `PeekCI`, so the check never waits.
- **The affected set (I3b).** `AffectedSet` gives the edited packages plus every package that imports one of them through `changedpkgs.ImporterClosureChecked`. It returns `Closure.Testable`, so a package that no longer exists is not tested. It fails when the module cannot be listed.
- **The edited packages (I3b).** `editedPackages` takes the packages from the paths that the prefix tip changes since the batch base, read with `Repo.changedPaths`. It does not read `DeliverableRecord.Scope`, because the fleet writes inbox task ids into that field.
- **The path mapping (I3b).** `changedpkgs.PatternOf` is the one home of this rule. A path under a `testdata` directory maps to the parent of that directory, for each file type, a Go file too. `go/go.mod`, `go/go.sum` and each path under `go/vendor/` map to `./...`. Another path under `go/` maps to its directory. A path outside `go/` maps to nothing.
- **The closure limit (I3b).** The closure follows production imports and the direct test imports of a package. A package that reaches an edit only through the imports of a test import is not in the set, and L3 covers it.
- **The flake rule (I3b).** A red package or a red predicate runs one more time.
- **The red with an error (I3b).** A predicate run that returns a verdict with a red and an error is red. This is the shape of `acsrunner.Run` when the predicate package does not compile on the combined tree. A pass on the second run is a flake. The name goes to `LayerVerdict.Flaky` and `BatchResult.Flaky`, and nothing is ejected. A flaky package is not stored as green.
- **The runner error (I3b).** A runner error is fatal. `PackageTest` returns a `TestOutcome` and an error. An error means that the test cannot run, for example a failed checkout or a cancelled context. The check stops and ejects nobody. A red package keeps its test output in `LayerVerdict.Output` and in the error of the ejection.
- **The tested tip (I3b).** `BatchResult.Tip` is the tip of the landed prefix, the commit that L2 tested. It is the batch base when nothing landed. L2 does not move the branch.
- **The predicate flake (I3b).** A predicate that is red on the first run only is a flake too.
- **The verdict record (I3b).** `BatchResult.Verdicts` holds one `LayerVerdict` for each deliverable: the packages that ran, the packages that the store skipped, the flakes and the reds. The `Verdicts` interface (`Green`, `Record`) is a consumer seam. It is not yet the shape of `internal/testverdict.Store`: the store needs a key, a gate and a log. The owner item `wave-integration-wire-batch-test-into-the-train` settles the shape of the port when it writes the adapter.
- **The verdict skip (I3b).** A package with a green verdict on the same key is skipped and is not stored again. `acsrunner.Verdict` is the predicate result, from the same runner that the ship phase uses.
- **The gate verdict (I2).** A gate gives a red verdict as a `*GateRed` error, and only that error ejects the deliverable. Any other gate error means that the gate did not run, for example a binary that did not start. It is a plain error, so the compose does not send an innocent deliverable back to its lane. Pinned by `TestCompose_ARedGateEjectsAndKeepsTheBranch` and `TestCompose_AGateThatCannotRunIsAnErrorNotAnEjection`.
- **Why a loop (I2).** An earlier draft drove `fleet.PrefixQueue` with all of its features off: one group, no window and no trim. That needed a new package, a memo and a side channel for errors, and the loop gives the same result. So the loop replaced it.
- **The prefix check (I2, decision D16 L1).** `Composer.PrefixCheck` puts each record into a `prefixqueue.PrefixQueue` as a lane with no files and the tier `TierRollup`. So all records stay in one group, and `ResolveCulprit` tries the prefixes A, A+B and A+B+C. A memo keeps the tip of each prefix, so each prefix composes one time. The check moves the branch one time, to the tip of the landed records.
- **The ejection brief (I3, decision D6).** `Ejection.Brief` writes the text that goes to the lane: the cycle, the cause, the conflicted paths, the reason and the diff that the deliverable met. The diff is cut at `MaxBriefDiffBytes`, and the brief says so.
  - The diff sits between the fence lines `BriefDataBegin` and `BriefDataEnd`. The brief tells the lane to read that text as data and not as an instruction. `fence` removes both fence lines from the diff.
  - An event field cannot hold the brief. The signal center cuts a field to 512 runes and changes each newline to a space. So `Ejection.WriteBrief(dir)` writes the brief to `BriefPath(dir, cycle)` in the wave directory (`WaveDir`) and returns the path. `Ejection.Fields(path)` is pure. It returns `FieldCause`, `FieldPaths` and `FieldBriefFile` for the event.
  - `ReadBrief` reads the file back. It refuses a path that is not a `brief-<cycle>.txt` file, and it refuses an empty file.
  - `CodeEjected` is the one home of the code `SHIP_INTEGRATION_EJECTED`. The ship and the orchestrator both use it.
- **`GitError` (I2).** `SysGit` returns a `*GitError` with the arguments, the exit code, the output and the error output. `git merge-tree` exits with 1 on a conflict and prints the conflicted paths. The compose needs both facts.
- **The integration record (I10, decision D19).** `IntegrationRecord` holds the wave, the batch index, the base, the branch, the tip, the PR, the members and the lease epoch. `IntegrationRecord.Batch` is the one projection to a `Batch`. `Validate`, `PushBranch`, `PublishBranch` and `DeleteBatch` all use `Batch.check`, so the branch shape has one home. A resumed compose can use the same projection.
- **The record file (I10).** `WriteIntegrationRecord` and `ReadIntegrationRecord` keep one file for each wave at `IntegrationRecordPath`, which is `WaveDir` plus `.json`. They share the atomic publish with `WriteRecord` (`recordFile.publish`).
- **The record checks (I10).** `ReadIntegrationRecord` refuses a record that sits in the file of another wave. `WriteIntegrationRecord` refuses an epoch lower than the epoch on disk.
- **The branch writes (I10).** `Repo.PublishBranch` is the first write of a batch branch. Its lease says that the remote branch must not exist. `Repo.PushBranch` is each later write, with `--force-with-lease` on the recorded tip. Both push to `origin`.
- **The batch delete (I10).** `Repo.DeleteBatch` deletes the local branch only at the batch tip. The all-zero object id is not an object id (`fullObjectID`). Git reads it as "any value" in a delete, and as a delete in a push.
- **The adoption (I10).** `Adopter.Adopt` checks the record, the epoch, the local branch and the branch on `origin`. Only an exit code 1 of git is a moved branch (`ErrBranchMoved`). Any other git failure is returned with its cause.
- **The fence (I10).** A newer epoch closes the PR through `PRCloser`, with the head branch. Then it writes a fence commit on the recorded tip, with the same tree.
- **The fence push (I10).** The fence always moves the remote branch, with a lease on the remote tip that `Adopt` read. When the branch is not on `origin`, the lease says that the branch must not exist, so the fence creates it. So the lease of an older holder fails. `PublishBranch` of an older holder fails too. The adopted record holds the fence commit as its tip.
- **The order score (I1, decision D3)** is a pure function in `order.go`.
- **The flush policy with the adaptive cap (I4, decisions D7 to D9)** is a pure function in `flush.go` and `cap.go`.
- **The pool id (I14, PR (a)).** The loop mints one pool id for each pool with `core.AllocateCycleNumber`. The id names the record directory `integration-<pool>`. `CycleSpec` does not hold it. The cycle run receives it as `--pool N`.
- **The record set (I14, PR (b)).** `ListRecords` is the one home of the lane records. It returns the records and each read failure.
  - It sorts the pool directories by number, so pool 999 comes before pool 1000. A named directory sorts after the numeric ones.
  - `FindRecordByCommit`, `RecordForCommit` and `RecordSet.Owned` are projections of it. `FindRecordByCommit` returns the record of the first owner.
  - `MemberKey` names a member by its cycle and its patch ids. `Owned` gives each member to its first numeric pool.
- **The ancestry check (I14).** `Repo.IsAncestor(ctx, sha, ref)` runs `git merge-base --is-ancestor`. Exit code 1 means false. Any other failure is an error, so a failed git call never reads as "not landed".
- **The signal codes (I14).** `CodeMerged`, `CodeComposed` and `CodeFlushed` join `CodeEjected` in this package. The ship phase keeps the registry of the codes and uses these values.
- **The wave record type (I14, PR (a)).** `WaveRecord` holds the pool, the epoch and the shadow base. It also holds the batches, the members, the decisions, the failures and the end mark. `IntegrationBatch` is one batch. `MemberState` holds a status and an independent `Landed` flag. `Validate` checks the branch name of each batch with `PoolBranch`, and it checks the epoch of the wave.
- **The wave record file (I14).** `WriteWaveRecord` and `ReadWaveRecord` keep one file for each pool at `WaveRecordPath`. They share the atomic publish with the other records. `FileWaveStore` is the `WaveStore` that the driver uses.
- **The epoch (I14, PR (b)).** `EpochHolder` claims the next number of `.evolve/integration-epoch` once, under a lock file. `Current` reads the file. The loop config holds one holder, so a chained batch keeps the number.
- **The driver (I14, PR (b)).** `Driver.Tick` checks the stage, the epoch and the record, resumes once, admits the new members, decides the flush with `DecideFlush` and runs the actor. A stage with no actor fails with `SHIP_INTEGRATION_DRIVER_FAILED`, so enforce does not start. `Start` runs one goroutine that serves a timer and one wave-end request. `Run.Finish` cancels the owner context at its limit and always waits for the goroutine.
- **The shadow actor (I14, PR (b)).** `ShadowActor` composes each member on the pool branch `integration/p<pool>-b<n>` from the held base. A conflict is `conflicted`, or `conflicted_base_ahead` when the lane base is not an ancestor of the chain base. It emits these shadow signals: `_COMPOSED`, `_EJECTED` with `shadow=true` and no brief. `Landed` comes from `IsAncestor` on `refs/evolve/integration-main`. `Resume` and `WaveEnd` delete the pool refs.

## Invariants

- A trailer match with a different patch-id is not the cycle. Pinned by the landed tests in this package.
- A commit with the trailer and other changed lines is not landed. The same lines at another place are not landed when the neighbor lines differ. The same change at the same place is landed. Pinned by `TestLandedOnRefRejectsACommitWithOtherContentAfterAPeerEdit`, `TestLandedOnRefRejectsTheSameLinesAtAnotherPosition` and `TestLandedOnRefReadsTheSameChangeAtTheSamePlaceAsLanded`.
- One landed commit satisfies one commit of the record. Pinned by `TestFindLanded_ConsumesEachLandedCommitOnce` and `TestLandedOnRefNeedsACommitForEachCommitOfTheRecord`.
- A cycle with only some of its commits on the ref has not landed. Pinned by `TestFindLandedNeedsEveryCommitOfTheCycle`.
- A record vouches only for a commit that it holds (`HoldsCommit`). The ship, the lost-landing floor and the inbox closeout each ask about one commit. Pinned by `TestLanded_ARecordThatDoesNotHoldTheCommitDoesNotVouchForIt` and `TestDetectLostLanding_ARecordThatDoesNotHoldTheBindingCommitDoesNotVouchForIt`.
- `Repo.LandedOnRef` puts `--end-of-options` before the revision range, so git never reads a `base_sha` of a record as an option. Pinned by `TestLandedOnRefNeverReadsABaseAsAGitOption`.
- `Repo.LandedOnRef` reads each candidate SHA from git, not from a commit message. It runs `git log -z`, and a commit message cannot hold a NUL byte. Pinned by `TestLandedOnRefReadsEachShaFromGitNotFromAMessage`.
- `Repo.PatchID` accepts only a full object id, and it puts `--end-of-options` before the SHA. Pinned by `TestPatchID_RefusesAnythingButAFullObjectID`.
- A record counts only when the patch-id of each of its commits is the real patch-id of that commit. So a planted record cannot pair an unlanded SHA with the patch of a landed commit. When a recorded commit is no longer in the repository, the check fails closed, and the cycle reads as not landed. Pinned by `TestLandedOnRefRefusesARecordWhosePatchIsNotItsOwnCommit`.
- `WriteRecord` stages the record in a new file with a random name (`os.CreateTemp`), so it never writes through a link at a staging name. Pinned by `TestWriteRecordNeverWritesThroughALinkAtAStagingName`.
- A record with a missing D2 field does not validate and is not written.
- A compose refuses a record before it runs git when a commit, a lane base or the audit tree is not a full object id. It also refuses an audit artifact digest that is not 64 lowercase hex characters, and a trailer that is not the trailer of the cycle. So a record cannot put an option into git or a trailer line into the message. Pinned by `TestCompose_RefusesAnUnsafeInputBeforeGit`.
- Each git call of the compose puts `--end-of-options` before a revision, except `git commit-tree`, which does not accept it. The compose gives `commit-tree` only a checked tree id and the checked batch tip. Pinned by `TestCompose_NeverPassesAMergeTreeOutputThatIsNotAnObjectIDToCommitTree`.
- A textual conflict ejects and runs no gate. Pinned by `TestCompose_ATextualConflictEjectsWithNoGateRun` and `TestPrefixCheck_AConflictEjectsWithNoGateRunAndTheRestLand`.
- At `shadow`, the compose and the prefix check call no gate. Pinned by `TestCompose_AtShadowComposesTextuallyAndCallsNoGate` and `TestPrefixCheck_AtShadowComposesTextuallyAndCallsNoGate`.
- The composed commit carries the cycle trailer and the audit binding. When the batch held no change in the context lines of the record, `Repo.LandedOnRef` finds the cycle on the batch branch. Pinned by `TestCompose_OneCommitWithTheCycleAndTheAuditBindingTrailers`.
- With A, B and C, where C breaks the gate, the prefix check passes A and A+B and fails A+B+C. It ejects C with the diff of A+B. Pinned by `TestPrefixCheck_PassesAAndABAndFailsABCThenEjectsCWithTheDiffOfAB`.
- An ejection or a failure does not move the batch branch. Pinned by the ejection tests and `TestPrefixCheck_AGitFailureStopsTheCheck`.
- With two deliverables that pass alone and fail together, L2 runs both predicate sets on the combined tree and ejects the later one. Pinned by `TestBatchTest_TwoDeliverablesThatPassAloneFailTogetherAndTheLaterOneIsEjected`.
- The affected set holds each package that imports an edited package. Pinned by `TestAffectedSet_IncludesEveryPackageThatImportsTheEditedOne`.
- A test that fails and then passes is a flake, and nothing is ejected. Pinned by `TestBatchTest_AFlakeIsRecordedAndEjectsNothing`.
- A package with a green verdict on the same key is skipped and recorded as skipped. Pinned by `TestBatchTest_APackageWithAGreenVerdictOnTheSameKeyIsSkippedAndRecorded`.
- At `shadow`, the batch test runs nothing. Pinned by `TestBatchTest_AtShadowRunsNothing`. An unknown stage or a nil seam is an error. Pinned by `TestBatchTest_AnUnknownStageIsRefusedAndANilSeamIsRefused`.
- A record whose scope is a task id still gets the tests of the packages that its commits edit. Pinned by `TestBatchTest_ATaskIDScopeStillTestsThePackagesTheDiffEdits`.
- A path under a `testdata` directory or under `go/vendor/` still selects a package test. Pinned by `TestBatchTest_ADeliverableThatEditsOnlyAGoFixtureOrAVendoredFileStillTestsAPackage` and `TestPatternOf_NamesTheGoTestPatternOfEachPathUnderGo`.
- After the L1 prefix check, `Check` still ejects the real culprit. Pinned by `TestBatchTest_AfterTheL1PrefixCheckTheSearchStillStartsFromTheBase`.
- A verdict is keyed on the tip that it tested. Pinned by `TestBatchTest_TheSeamsKeyTheirVerdictsOnTheTipUnderTest`.
- A package that no longer exists is not in the affected set. Pinned by `TestAffectedSet_LeavesOutAPackageThatNoLongerExists`.
- A runner error does not eject a lane. Pinned by `TestBatchTest_APackageRunnerFailureStopsTheCheckAndEjectsNobody`.
- A predicate verdict with a red and an error is red. Pinned by `TestBatchTest_APredicateThatFailsWithAVerdictIsRedAndNotFatal`.
- A batch ejection holds the diff. Pinned by `TestBatchTest_ABatchEjectionHoldsTheDiffTheDeliverableMet`.
- L2 never runs the gate and never moves the batch branch. Pinned by `TestBatchTest_L2NeverRunsTheGate` and `TestBatchTest_L2NeverMovesTheBatchBranch`.
- A console record keeps its PR number through L2. `Landed`, `Verdicts` and the ejection use `DeliverableRecord.Ref`, and a console record gets no cycle predicate. Pinned by `TestBatchTest_ConsoleRecordsKeepTheirIdentityThroughL2`.
- A brief never holds more than `MaxBriefDiffBytes` of diff. Pinned by `TestEjectionBrief_ADiffOverTheLimitIsCutAndSaysSo` and `TestEjectionBrief_ADiffOfExactlyTheLimitIsNotCut`.
- The whole brief, with its newlines and its cut notice, reaches the reader after the event went through the signal center. Pinned by `TestEjectionFields_ADiffOfTheFullLimitSurvivesTheSignalCenter`.
- A record whose branch is not the branch of its wave and index does not validate. Pinned by `TestIntegrationRecord_RefusesABranchThatIsNotTheBranchOfItsWaveAndIndex`.
- The zero object id never reaches git as a tip. Pinned by `TestDeleteBatch_RefusesTheZeroObjectID` and `TestPushBranch_RefusesUnsafeInputBeforeGit`.
- A batch publishes, resumes and pushes again with no hand push. Pinned by `TestBatchLifecycle_CutPublishRecordAdoptPushWithNoHandPush`.
- After an adoption, the holder of an older epoch cannot push or publish the branch, also when the branch was not published before. Pinned by `TestAdopter_AdoptionFencesTheBranchSoAStaleHolderCannotPush` and `TestAdopter_ABranchThatWasNeverPublishedIsFencedOnTheRemoteToo`. The journey is pinned by `TestJourney_ANewLeaseHolderTakesAnUnpublishedBatchAndTheOldHolderIsShutOut`. An older holder cannot write a lower epoch to the record file. Pinned by `TestWriteIntegrationRecord_RefusesToRollTheEpochBack`.
- Without a record, callers keep the ancestry rule of today.

## Limits

- The driver runs at shadow only. The design of the driver, the wave record and the shadow measure is in [integration-driver](../integration-driver.md). Enforce has no actor and is PR (c).
- The compose engine is built. `Train` composes with `Composer.Compose` at `shadow`. `PrefixCheck` has no production caller.
- The batch PR and the PR train are built. The ejection brief to the lane (I3) and the integration record (I10) are not built yet.
- The compose engine and the L1 prefix check (I2) are built. Nothing in production calls them yet.
- Nothing in production calls `Ejection.Fields` yet, and the ship emits no `SHIP_INTEGRATION_EJECTED` event. The ship emit and the call of the compose at `shadow` belong to the next component of ADR-0147 that wires the compose into the ship. Until then, the code is registered and the brief is built only by tests.
- The batch test (I3b), the batch PR (I5) and the integration record (I10) are not built yet.
- The integration record primitives (I10) are built and tested. Nothing in production calls them. The stage stays `shadow`.
- The ejection brief to the lane (I3), the batch test (I3b) and the batch PR (I5) are not built yet.
- What I10 still needs from other components, for `enforce`: a reader in `go/internal/core` for a persisted lease epoch (only an in-memory counter exists today).
- It also needs a `gh` adapter that implements `PRCloser`. The adapter closes a PR that is already closed without an error.
- It also needs the discard path of D19, the caller that writes the record, and the push of the batch PR (I5, I11).
- The epoch check of `WriteIntegrationRecord` reads the file and then writes it. It does not hold a lock. Two holders that write at the same time can pass the check. The fence on the remote branch is the guard for the branch, and the lock belongs to the wiring of the lease.
- `Adopt` closes the PR before it writes the fence commit. If the fence fails, a retry closes the PR again, so the `gh` adapter must accept a PR that is closed already.
- A crash after the fence push and before the record write leaves two states. The remote branch is at the fence commit. The record is at the old tip. A second `Adopt` of that record gives `ErrBranchMoved`. The discard path of D19 (I5) must take this state as input.
- The fence commit message names the epoch. So a resume can find a fence that was pushed and not recorded.
- A holder that reads the record again receives the new epoch and the new tip, so `PushBranch` and `WriteIntegrationRecord` do not stop it. The caller must compare its own lease epoch with the record. This check belongs to the wiring of the lease (I11).
- The record file is one file for each wave. A write of another batch index at the same epoch replaces the earlier batch. Until I5 decides one record for each batch, the batches of a wave must not overlap.
- The fence commit has no `Evolve-Cycle` trailer. `LandedOnRef` skips it. I5 must drop or recompose the fence commits before a flush to `main`.
- A corrupt record file blocks each later write for that wave. This is on purpose, and it is pinned by `TestWriteIntegrationRecord_NeverReplacesAFileItCannotReadBack`. The discard path (I5) removes such a file.
- `DeleteBatch` deletes the local branch only. The cleanup of the remote branch belongs to I5.
- The compose sets no precondition of the proof (`BaseNotAncestor`, `AuditedTreeMissing`, `CompileRed`). So the proof gives `T1` to `T3`, and no tier-T4 ejection occurs yet.
- A record with more than one commit composes as one commit. Its patch-id is the patch-id of the sum, so `Repo.LandedOnRef` finds only a record with one commit. The identity of a record with many commits is an open item for I3.
- The batch test (I3b) is built. `BatchTest.Check` has no production caller. The train lands on CI alone until an owner wires it.
- The inbox item `wave-integration-wire-batch-test-into-the-train` owns the wiring. It owns the three adapters, the branch move to `BatchResult.Tip`, and the output limit. It also owns the split of a host failure from a build failure. It owns the rest of the L2 row too: the repo-contract pack, cover-changed, cover-strict, build, vet and gofmt.
- The adapters bind three seams. `PackageTest` binds to a checkout of the tip. `PredicateRun` binds to `acsrunner.Run`. `Verdicts` binds to `testverdict.Store`. The ship phase is unchanged.
- The L2 repo-contract pack, cover-changed, cover-strict, build, vet and gofmt are not in the batch test yet. `go test` covers the build and part of vet. The rest join as further `PackageTest` seams with the adapters.
- After an L2 ejection, the batch branch still holds the L1 tip. The owner item must move the branch to `BatchResult.Tip`. It must refuse a batch with a tip that was not tested.
- A change outside `go/` selects no package test. A Go test can read such a file, for example a document. The repo-contract pack of the owner item covers this. L3 covers it until then. `LayerVerdict.Ran` is empty for such a change.
- A predicate that fails without a test event, for example when the host kills `go test`, reads as the red `egps/no-predicates`. The error text of the run goes to `LayerVerdict.Output`, so the lane brief holds the cause. Pinned by `TestBatchTest_APredicateRunErrorReachesTheLaneBrief`. `acsrunner` has no way to tell a host failure from a build failure. The owner item must separate the two.
- `LayerVerdict.Output` holds raw test output without a size limit. The owner item and the ejection brief (I3) must set a limit and frame the text as data.
- `Check` and `PrefixCheck` share the culprit-search skeleton in two copies, and `Check` selects "no gate" through the shadow stage of a copy of the composer. A later change removes both. The change is in `prefix.go` and `compose.go`.
- Only a live wave can show that production reaches this path. Today no production code calls `BatchTest.Check`, and the stage is `shadow`.
- The compose makes the patch again on a different tip. A patch-id of one context line does not change when a peer edits a line two lines away. Pinned by `TestCompose_ARecordWhoseContextAPeerChangedReadsAsLanded` and `TestLandedOnRefSurvivesAPeerEditTwoLinesFromTheCycleChange`. A record with more than one commit still misses, because its patch-id is the patch-id of the sum.
- The patch-id cannot tell apart two places that have the same neighbor lines, for example a repeated block. The trailer limits the exposure to commits of the same cycle. I3 closes the limit when it binds the identity to the commit of the compose.
- I3 must bind the identity to the commit that the compose made, before the ledger, the closeout and the consume check use it. The identity of a record with many commits is an open item for I3.
- The gate result is not cached yet. The verdict store of D5 comes with I3b.
- Until they exist, `fleet.integration.stage` stays `shadow`, and a fleet ship writes the record and lands as before.

## The console PR train

A lane record has a cycle number and a trailer. A console PR record has the source console-pr, a PR number and no cycle number. DeliverableRecord.Ref gives the number of either kind, and Label gives its name for a message.

The review binding of a console PR covers the change of the PR. Train.Record gives the binder the evidence: the commits, the changed paths and the digest of the diff. CoversChange owns the rule: a review record counts only when its tree equals that digest, and it owns the text of the refusal. Each caller asks CoversChange, and AttestedBinding(ev, artifact) then binds the digest of the change. ClassBinding accepts a class only when the rule of the class covers the paths.

The commit gate writes the review record, and it holds a copy of each launch record that it names. A review record of a docs-only change needs a run of the docs review, and the plain name does not satisfy the check. The class `docs-review` checks only the paths, and it proves no run. The caller owns the record schema and the closed list of classes, because this package cannot import the commit gate. That package imports this one through core.

The constant `RatchetListsClass` names the class of the PR that the boundary step `ratchet-tighten` opens.

- A record with this class sets `Deliverable.Tail`. `compareDeliverables` puts a Tail record after every other record. So a ratchet PR composes last, and a semantic clash ejects it and keeps the lane PRs.
- A caller in `cmd/evolve` makes the binding with `ClassBinding`. The class is not in the list of the `--class` flag.
- `Composer.message` writes `Closes-Inbox: none` on the composed commit of a console PR when the PR names no inbox id and its commits declare a trailer. This keeps the CI trailer check green for a batch PR with one ratchet PR.
- Pinned by `TestOrderDeliverablesComposesTheRatchetListsPRLast` and `TestConsoleComposeMessageSaysNoneWhenThePRDeclaresNoIDs`.

Train plans and lands the ready PRs. Plan does three things and pushes nothing:

- It refuses a PR whose head is not the last recorded commit.
- It sets aside a PR that is already on main.
- It composes the rest in a scratch branch. The branch name holds the wave and "-plan", so a plan never meets the branch of a landing.

Land does these steps, and it never changes a member branch:

- It opens one batch PR and moves main with one fast-forward.
- It closes the inbox items that the landed commits name.
- It closes each landed PR with a link to the batch, and it spends the record.

### The main check and the steps

The file is `mainci.go`. The design is in [plan §12](../../plans/wave-integration-2026-10.md#12-amendment-of-2026-11-17-the-train-checks-main-first-and-prints-each-step), decisions D38, D39 and D41.

- `Plan` reads the head of `main` once. It gives that commit to `checkMain` and uses it as the base of the scratch compose.
- `checkMain` asks the `MainCI` port for the verdict of the base. A green verdict gives `MainGreen`, and a pending result gives `MainPending`.
- A red verdict, `ErrNoRun` and a `RunConclusionError` give a `MainRefusal`, unless `MainRedFix` is set. Any other error stays an error, so a `gh` outage never reads as a red main.
- `GhCI` gives the typed results at their source: `runID` gives `ErrNoRun`, and `verdict` gives `RunConclusionError`. With no `Settle`, `verdict` gives `ErrRunPending`.
- `PeekCI` reads a run once with no watch and no wait. The dry run uses it. The real run uses the raw `GhCI`, not the gated port, so a red main never asks the main-red stop.
- `Merger` emits a typed `Step` for each CI run, verdict, rerun, split, hold and landing through `Progress`. The command formats the `step:` line. A `Merger` with no `Progress` emits nothing.
- Pinned by `TestTrainPlanChecksTheCIOfTheBaseItPlansOn`, `TestPeekCIReadsTheRunOnceAndNeverWatchesIt`, `TestMergerEmitsEachStepOfARedSplitAndTheLandings` and the `TestRunBatch_*` journeys of `cmd/evolve`.

## The base check of a red batch

The files are `batchpr.go`, `train.go`, `runlog.go` and `ghci.go`. The design is in [the plan](../../plans/train-red-batch-attribution-2026-11.md).

- `Merger.Base` is a func port. A nil port keeps the split. When the rerun of a batch stays red, `Merger.land` calls the port with the base of the same pass, before it splits. Each level of a split calls it again.
- A port error stops the land. No split follows. `Merger.land` emits a `StepHold` step with the base, the batch and the tip. The outcome keeps the PRs that landed before the hold.
- The port is not called on a green verdict or on a flake.
- `Train.holdOnBase` wires the port to `checkMain`. A `MainRefusal` holds the batch. A base that is still pending also holds it. `MainRedFix` gives `MainRedOverridden`, so the batch splits as before. `ErrRunTimeout` stops the land with that error.
- `GhCI.Runs` is a `RunLog`. `GhCI.Watch` writes the run id that its one `runID` lookup finds, keyed by the tip. `Step.Tip` and `Step.Base` let the command read the run from the log. The `CI` and `MainCI` interfaces do not change.
- `batcher.compose` takes its base from `rev-parse refs/evolve/main` after its fetch. It checks each kept member with `Repo.CheckLanded` against that base. A member that main took goes to `Composition.OnMain`, and `Merger.land` adds it to `Outcome.OnMain`. `settle` closes it with the text of `alreadyLanded`. `EnforceActor` marks it as merged.
- The command prints the hold line, emits one `SHIP_INTEGRATION_BATCH_HELD` signal through the batch event origin, and exits with the code of a main refusal.
- Pinned by `TestMergerHoldsARedBatchWhenTheBasePortRefuses`, `TestTrainLandHoldsARedBatchWhenTheBaseIsRed`, `TestTrainLandClosesAMemberThatMainTookDuringTheRunAsAlreadyLanded` and `TestRunBatch_HoldsARedBatchOnARedBaseAndSaysSo`.

## The main-state steps of the local train

The file is `stepmain.go`. It is slice S4b of [local-first-s4](../local-first-s4.md), decision D18.

- `StepMainCI` wraps a `MainCI`. After the inner `Watch` gives a verdict with no error, it calls `After` with the watched tip. A watch error passes with no step.
- A step error is the error of the wrapper, with the verdict that the inner `Watch` gave.
- `StepMain` wraps a `Main`. After the inner `FastForward` moved `main`, it calls `After` with the new head. A move error passes with no step. A step error comes after the landing, so `main` has moved.
- This package imports no stop package. The caller gives `After`, so the rule of the stop stays in `cmd/evolve`.
- Pinned by the `TestStepMain*` tests, with 100% of the statements of the file.

## The stop gate of the train

The file is `stopgate.go`. The design is in [gate-contract-g4-base-red-attribution.md](../gate-contract-g4-base-red-attribution.md), section 13.

- `StopGate` puts two questions about a red `main` into the ports of the train. The train code does not change.
- `StopGate.CI` wraps a `CI` port. When the inner `Watch` gives a red verdict and no error, the wrapper asks `Red` for the PR.
- An error of `Red` is the error of `Watch`, with the red verdict. A green verdict and a watch error pass with no question.
- `StopGate.Main` wraps a `Main` port. `FastForward` first reads the head of `main`, then asks `Admit` with the head and the tip.
- An error of the head read or of `Admit` stops the landing, and `main` does not move.
- `Admit` gives a function for the landing. The wrapper calls it only after the inner `FastForward` moved `main`.
- An error of the inner `FastForward` is the error of the wrapper, and the function does not run.
- This package imports no stop package. The caller gives the two functions, so the rule of the stop stays in `selfheal` and `mainstop`.
- The file is on the protected surface as a gate guarantee.
- The wiring of the two functions is in `cmd/evolve`. `integrationEnv.train` builds each production train behind the `StopGate` that `integrationEnv.stopGate` makes.
- Pinned by the `TestStopGate_*` tests, with 100% of the statements of the file.
- **Redelivery at shadow (EnforceActor card part 0).** `Driver.noteRedelivered` acts on a member that is not pending and is delivered again under new patch ids. At stage `shadow` it stores the new patch ids in `MemberState.Redelivered` and writes no `DriverFailure`. At any other stage, or when the stage cannot be read, it keeps the failure. A delivery with the patch ids of the member is a no-op.
  - `evolve integration status` prints the member with its redelivered ids, and the `clean` verdict does not count them. Pinned by `TestDriver_AtShadowARedeliveryIsInformationOnTheComposedMember`, `TestDriver_AtEnforceARedeliveryAfterAComposeIsRecordedAsAFailure` and `TestPromotionReachableByGoodBehavior`.
- **The batch test in the train (cycle 2442).** `Train.L2` holds the `BatchTest`. At the enforce stage, `batcher.compose` calls `Check` after the L1 compose and before `CI.Open`. It keeps the landed members, adds the L2 ejections (cause `batch`, briefed through `Host.Comment`) and moves the batch branch to the tested tip. A shadow stage runs no seam.
- **The host kill (cycle 2442).** A host failure of a package test, a predicate run or a pack step stops `Check` and ejects nobody. `acsrunner.IsHostFailure` finds it, also through a join. A predicate package that does not compile keeps its red and ejects.
- **The L2 pack (cycle 2442).** `L2Pack` gives six `PackStep` values: repo-contract, cover-changed, cover-strict, build, vet and gofmt. Each step checks out the tip and runs one command in `<checkout>/go`.
  - A non-zero exit is red, and a gofmt listing is red. The first red step ends the pack.
  - A command error is a host failure.
  - The composer gate of L2 runs `l2Gate`, and `Check` composes in shadow.
  - `l2Gate` checks out each composed tip, runs `go build` for `T1` and `T2`, and runs `go build` and `go vet` for `T3` and `T4`.
  - `TestGateSoak_ABatchOfMembersCostsTwoGateCommandsPerMemberAndMergesAll` measured `BatchTest cost per batch: 944 ms` for 4 members.

## The commit chain of a PR

The files are `consolepr.go`, `train.go` and `deliverable.go`.

- `Evidence.Changes` holds one `CommitChange` for each commit of the PR: `SHA`, `BaseSHA`, `DiffSHA` and `Paths`. `Evidence.Commits` stays the ordered list of SHAs.
- `DiffSHA` of a commit comes from `treestate.Between` over the parent and the commit. The digest equals the name of the review record that the commit gate wrote for that commit.
- `ChainedBinding` takes the evidence and a `ChangeCheck`. It checks the commits in order and stops at the first refusal. The refusal names the commit, its digest and the restore command at its parent.
- The binding has `Kind` `commit-chain`. `TreeSHA` is the digest of the whole change, and `ArtifactSHA` is the digest of the ordered record digests.
- `bindingErr` accepts the kind only with a tree and no review class. The composed message of the PR adds the trailer `Evolve-Audit-Kind: commit-chain`.
- This package does not import `commitgate`. The caller gives the `ChangeCheck`.
- Pinned by `TestEvidence_CarriesTheChangeOfEachCommit`, `TestEvidence_AFailedCommitChangeIsReported`, `TestChainedBinding_BindsEveryCommitRecordInOrder`, `TestChainedBinding_ACommitWithNoRecordIsRefusedByName`, `TestChainedBinding_TheKindNamesTheChain`, `TestChainedBinding_AMalformedKindIsRefused` and `TestRepoRunner_CarriesGitOutputAndExitCode`.
- **The batch-start settle (cycle 2456).** `Train.Settle` runs at the start of `evolve integration batch`, and a dry run does not run it. A batch can stop after it moved `main`. Then the records of the landed PRs and their batch PRs stay open, because the end-of-run settle did not run.
  - A record of a PR that the host reports as not open is spent, and one line names the PR. A record of an open PR whose change is on `main` is closed with the landed note and spent, and its inbox items move.
  - An open batch PR closes only when all of its commits name a `Source-PR`. Each named PR must be closed, on `main` or settled in the same pass. Else the batch PR stays open.
  - `PRHost.State` and `PRHost.OpenBatches` are the two host reads. `GhHost` uses `gh pr view` and `gh pr list`. A failed read is an error of the settle. The batch stops after it prints the lines of the work done.

## The production enforce actor (I14 slice 1)

- **The lane batcher.** `LaneBatcher.For(PendingBatch)` returns the `Merger.Compose` function of one flush. Each call deletes the ref `PoolBranch(pool, index)`, fetches `origin/main` with the explicit refspec, and cuts the branch from the live head. So a recheck, a red split or a second flush cuts from the main of that moment.
  - The composer stage is always `enforce`. `Missing()` returns `Gate` only when `Composer.Gate` is nil, and `productionEnforceActor` wires `l2Gate`.
  - Pinned by `TestLaneBatcher_AReCompositionAndASecondFlushCutFromTheLiveOriginMain`.
- **The compose rule.** `LaneBatcher` calls `Composer.composeAll`, the same loop as the train and the dry plan. It cuts through `Repo.CutFromOrigin`, which `StartBatchFromOrigin` also calls. So the plan and the enforce path cannot differ.
- **The stop gate.** The production `Merger` comes from `integrationEnv.enforceMerger`, which wraps `CI` and `Main` in the `StopGate` of the train.
- **One compose home.** `EnforceActor.Batcher` is the compose port. `Flush` returns `errTwoComposeHomes` when `Merger.Compose` is also set.
- **The cut base.** `Flush` records `Composition.Batch.Base` as the base of the batch, not the base that the driver passed.
- **Readiness.** `EnforceActor.Missing()` lists `Requeue`, `Promote`, `Briefs`, `Plane`, `CI`, `Main`, `Batcher` and the `Gate` of the batcher. The driver reads it through its own `readiness` interface, and `Check` returns `*MissingPortError`.
- **The plane sync.** `Flush` calls `syncPlane` when a member merged. The result goes to `FlushResult.Failures` and never to the returned error. `PlaneOf(repo)` wraps `SyncToOrigin`. `SyncToOrigin` fetches `origin/main` with `gitexec.FetchMainArgs`, the explicit refspec shared with `mainsync`.
- **The merged signal.** `recordLanded` emits `SHIP_INTEGRATION_MERGED` with the kind `ship.merged`, `fields.cycle`, `fields.pr` and `fields.tip`, for each landed member.
- **An ejection with no `Requeue` port** records a `DriverFailure` and returns an error. `LandingFeed` and `EnforceActor.Landing` no longer exist: the window feed lives in `orchestrator.Oversight`.
- **Persist before return.** `Driver.flush` copies `FlushResult.Batch`, `Members` and `Failures` into the record and adds the decision before it returns a `Flush` error. A merge followed by an error is thus persisted (`TestDriverFlush_AMergeFollowedByAnErrorStillPersistsMerged`).
- **Telemetry.** `publishFlush` and `fail` name the real stage and the PR of the batch. They stamp `shadow` only at the stage `shadow`. `IsShadow(fields)` reads that stamp.
- **Limits.** Enforce stays refused until slice 2 supplies the ledger ports; slice 4 wired `l2Gate` into the production batcher and L2. `LaneBatcher.cut` fetches `origin/main` with `gitexec.OriginBranchRefspec`.

- **The rollout gate (H6.0 to H6.4).** `RolloutCount.Count` is the one home of the clean shadow-wave count. The status verb and the driver gate both call it. `Count` walks the pools from the newest back.
  - A pool of stage `enforce` is skipped and stays unlisted.
  - A pool that is not clean, not chained or has an unreadable digest stops the walk. A crashed pool (no `Ended`) is not clean, so it stops the walk too.
  - A pool with `no evidence`, or with no decided member at the current decider version, is skipped with the reason `not measured: 0 decided members`.
  - A pool behind a stop gets its own reason, or `behind pool N, which stops the walk`.
  - The walk ends when it holds `RolloutNeed` pools and `SampleNeed` decided members.
  - `Readiness` has two parts. `Clean` holds the counted pools. `Bar` holds four items, each with a name, a pass flag and a reason.
  - `sample` needs n of 20. `scores` needs a scored member, no false ejection and no escape. `flakes` needs a share of flaky trees of at most 0.2. `mode` is the fourth item.
  - `mode` is a fixed refusal, `no pinned merge mode`, until slice S6. `Admits` is true only with `RolloutNeed` clean pools, no fault and no refused item. An item that nobody evaluated counts as refused, so a zero `Readiness` refuses.
  - `RolloutCount.Version` is a lazy port. `Count` calls it once, and only when a pool holds a verify. A version error (or no port) is a `Fault` that wraps `ErrDeciderVersion`, and the count is 0. `FaultLine` gives the label of the fault.
  - `PoolMeasureOf(record, version)` counts the decided members, the ejections, T and wait, the flaky trees and the scores of one pool. A verify of another version counts for nothing.
  - `MeasureOf(record, version)` is the one home of "measure a pool under a version port". `Count` and the status verb both call it. A pool with no verify does not read the port. A nil port or a port error is an error that wraps `ErrDeciderVersion`.
  - A member that two ejection rows name counts once in `Decided` and in `Ejected`.
  - `PInt`, `Flake` and `RunsPerLanded` give null, never 0, when the whole is 0 (`lanetime.Share`). `SumMeasures` adds the counts of the counted pools. `MeasureLine` prints one status line. It shows n, p_int, flake share, T and wait (p50 and p90), and runs per landed change.
  - The flake item passes at a share of exactly 0.2 and refuses above it.
  - `WaveRecord.Queue` (`*landqueue.State`) and `MemberState.Score` hold the inputs. A record with no queue keeps its bytes. `WaveRecord.HoldsVerify` is the one test of a measured pool. The gate walk and the status verb both call it, so a queue with no verify is not measured and prints no measure line.
  - `ChainPort` has two methods, `Seal` and `SealedAll`. `SealedAll` reads the chain once per count. `SealedWaveStore` wraps a `WaveStore` and passes `Ctx` to `Seal`. Each `Write` publishes the file, then seals the sha256 of the file bytes under the pool scope.
  - `Chained` returns true only when the digest of the file on disk equals the last seal. A missing file, an edited file and a pool with no seal return false, and read errors propagate.
  - `Driver.Clean` returns `Readiness`, and `Driver` caches it once per instance. At stage `enforce`, `Check` and each step return `*RolloutError` while `Readiness.Admits` is false. `RolloutError` carries the fault, the exclusion reasons and the refused bar items, and formats its header through `ReadyLine`. A driver with no `Clean` port also refuses.
  - `WaveRecord.Stage` holds the stage of the last write. `HeldBy` reads `firstEnforcePool` to check if a lower enforce pool has no `Ended`. At `enforce`, a later pool waits behind that pool with `*PoolHeldError`.
  - The adapter of `ChainPort` is `ledgerChain` in `cmd/evolve`. It records the digest under `integration.wave_record` (`wave-record/1`) in the pool scope, seals it with `SealStageEvidence` and keeps the highest sequence per pool in `SealedAll`.

## The local landing (ADR-0177, slice S1)

Spec: [local-first-integration](../local-first-integration.md). Plan: [local-first-integration-2026-12](../../plans/local-first-integration-2026-12.md). At `integration.main_source: local`, the train lands on `refs/heads/main` of the hub store. It calls no GitHub command.

`Train` holds no mode word. The composition root gives it the ports of the source: `Main`, `CI`, `Host`, `Sync` and `L2`. The order, the ejection, the split, the flake rerun and `MaxMoves` stay as they are.

- **`LocalMain`.** `Head` reads `refs/heads/main`. `FastForward` moves the branch with `git merge --ff-only`.
  - It finds the worktree that holds the branch in `git worktree list --porcelain`, and it runs the merge there. So the ref and the files of the plane move together.
  - A tip that is not a fast-forward of the head fails, and nothing moves.
  - `FastForward` asks `mainsource.Plane` for that worktree, with its own `Repo.Git`. The lookup moved to [internal-mainsource](internal-mainsource.md) in slice S3a, because `integration` reads main and the resolver must not import it.
  - A hub with no worktree that holds main fails with `mainsource.ErrNoPlane`. A plane that is `prunable` or whose directory is gone fails with `mainsource.ErrPlaneMissing`, and no merge runs. Pinned by `TestLocalMainFastForwardFromAnotherWorktreeMovesThePlaneThatHoldsMain` and `TestLocalMainFastForwardRefusesAPlaneWhoseDirectoryIsGone`.
  - `FastForward` holds the ship lock of the plane, `flock.ShipLockPath(plane)`, during the merge. A lane landing holds the same lock, so two writers of `refs/heads/main` never run together (S3-D10). Pinned by `TestLocalMainFastForwardWaitsForTheShipLockOfThePlane` and `TestLocalMainFastForwardHoldsTheLockWhileItMerges`.
  - The wait for that lock is bounded (`LockWait`, two minutes by default, through `flock.LockWithin`). A lock that is held too long gives an error that wraps `flock.ErrLockDeadline`, and no merge runs. No caller in this repository holds the lock when it reaches `FastForward`. The verbs of `evolve integration` take no ship lock. A lane landing holds the lock only around its own merge. Pinned by `TestLocalMainFastForwardTurnsASelfHeldPlaneLockIntoATypedError`.
  - Pinned by `TestLocalMainFastForwardMovesCheckedOutWorktree`, `TestLocalMainFastForwardRefusesMovedBase` and `TestLocalMainFastForwardNeedsAWorktreeThatHoldsMain`.
  - `integration` stays out of the import graph of `mainsource`. Pinned by `TestMainsourceImportsNoReaderOfMain`.
- **`LocalCI`.** It is the `CI` and the `MainCI` of the local train. `Open` writes the tip to `refs/evolve/batch/<branch>` and pushes nothing.
  - `Watch` answers from the verdict record `<dir>/<sha>.json`.
  - With no record, `Watch` runs each `PackStep` of `Pack` in order and stops at the first red tier. It writes the record with the schema `LocalCISchema` and the profile `batch`. Each tier has its seconds and its output. `keepOutput` (`tieroutput.go`) limits the output to 4096 bytes. It keeps each line that holds `--- FAIL`, `panic:`, `make: ***` or `timed out`, and each line that starts with `FAIL`. The tail of the output fills the rest of the limit.
  - Each tier also has `tokens`, the k of its run, read from the context with `ProcsOf`. A record from before the cap has no `tokens`, and a reader takes that as "no cap". A rerun keeps the `tokens` of each kept tier and stamps the new tiers.
  - Pinned by `TestLocalCIWatchKeepsTheTokensOfEachTierBesideItsSeconds`, `TestLocalCIRerunKeepsTheTokensOfEachKeptTierAndStampsTheNewTier` and `TestL2Pack_EachStepRecordsTheKOfItsContext`.
  - Pinned by `TestLocalCIRunKeepsTheFailureLineThatFallsOutsideTheTail`, `TestLocalCIRunKeepsEachKindOfFailureMarker` and `TestLocalCIRunKeepsTheFailureLinesFirstWhenTheyFillTheLimit`.
  - `mainsource.Plane` reads `git worktree list --porcelain` and returns the path of the worktree that holds main. On a bare hub, the first entry is the bare repository, and it never returns it. Pinned by `TestPlaneOnABareHubFindsTheLinkedWorktreeThatHoldsMain` in `internal/mainsource`.
  - `Rerun` drops the red tier from the record. It then runs that tier and the tiers behind it again.
  - A host failure of a tier writes no record.
  - `Watch` and `Rerun` return `ErrNoPack` when `Pack` has no step. A floor with no step runs no tier, and it passes each batch. The check runs before `Read`, so a record that exists does not hide a floor that is wired wrong. Pinned by `TestLocalCIWithNoPackRefusesWatchAndRerunEvenWhenARecordExists`.
  - `Read` refuses a record that is not sound. A wrong schema, a wrong commit, an unknown verdict and a record with no tier, red or green, are not sound. Pinned by `TestLocalCIReadRefusesAGreenRecordWithNoTier`. A tip that is not a full object id never names a path.
  - The record has the field `keys`. `run` parses the captured output of a red tier with `baseattr.ParseGoTest` before `keepOutput` cuts it, and it clears `keys` with `red` at its start. A record with no `keys` has no package keys. Pinned by `TestLocalCIRecordKeepsKeysThatTheStoredOutputCuts`, `TestLocalCIRerunClearsTheKeysOfTheOldRed` and `TestLocalCIWatchRunsThePackWhenTheRecordNamesOtherTiers`. `integration` imports `baseattr` for this.
  - `RerunRecord` is `Rerun` that also returns the record that it wrote. `evolve integration rerun` prints its line from that record. Pinned by `TestLocalCIRerunRecordReturnsTheRecordThatItWrote`.
  - Pinned by `TestLocalCIWatchRunsEachTierAndWritesTheVerdictRecordOfTheTip`, `TestLocalCIRerunRunsTheRedTierAgainAndTheTiersBehindIt` and `TestLocalCIReadRefusesAnUnsoundRecordAndATipThatIsNotAnObjectID`.
- **`LocalPeek`.** It reads a record and never runs a tier. A tip with no record gives `ErrRunPending`. So a dry run prints `CI pending` for a base that was not verified.
- **The pack once for each batch.** At `local`, the composition root builds no `Train.L2`. The stage of `L2` is the zero value, so `batcher.compose` calls no layer after a prefix.
  - `LocalCI.Pack` runs the pack once on the batch tip.
  - The production wiring gives it `LocalPack`: the steps of `l2Specs` and then the step `acs-durable`. `L2Pack` and `l2Specs` do not change, so the layer at `github` keeps its six steps. `ACSDurableArgv` is the one home of the argv of `acs-durable`, and the floor tier table reads it too.
  - Pinned by `TestLocalLandingRunsPackOncePerBatch`, `TestLocalPack_IsTheLayerPackAndTheDurableACSTierAtItsEnd` and `TestEveryUntaggedACSTestIsInTheDurableTier`.
- **A record covers the pack.** An unsound record stays an error. A sound record is covered when its tier names start the pack in order, and it is red or has a tier for each step. `Read` returns one `Coverage` value with the record: `Absent` for no record, `Partial` for another sound record, and `Covers` for a covered one. For a `Partial` record, `Read` returns the matching tiers, and `Watch` runs each step after them. `LocalPeek` answers `ErrRunPending`, and `RerunRecord` says that the record does not cover the pack.
  - Pinned by `TestLocalCIReadNamesTheCoverageOfEachRecord`, `TestLocalCIWatchRunsThePackForARedRecordWhoseTiersDoNotStartIt`, `TestLocalCIWatchRunsTheTiersThatTheRecordLacks`, `TestLocalCIWatchRunsTheWholePackForARecordInAnotherOrder`, `TestLocalCIReadKeepsTheErrorOfAnUnsoundRecordThatAlsoLacksTheTiers`, `TestLocalPeekReportsPendingForARecordThatLacksATier`, `TestLocalCIRerunSaysWhenTheRecordDoesNotCoverThePack` and `TestTrainAtLocalSourceRefusesABaseThatIsRedOnATierItsRecordLacks`.
- **A red record names its batch.** `Merger.split` takes the batch PR. When the halves reach one record, the ejection wraps `ErrCIRed` with the batch number and the tip. Pinned by `TestLocalCIRedBatchSplitsAndLandsCleanHalf`.
- **The `MainSync` port.** `Train.Sync` has three methods: `Sync`, `Unheld` and `Base`. `FetchSync` is the adapter at `github`. `LocalSync` is the adapter at `local`.
  - `LocalSync.Sync` copies `refs/heads/main` to `refs/evolve/main` with `update-ref`. It fetches no pull head.
  - `FetchSync.Sync` fetches `origin/main` and the head of each PR. It skips a reference that is not a PR number.
  - `Unheld` answers for a head that the hub store does not hold. `recHead` calls it. `LocalSync` gives a `Refusal` of that record, so a missing commit refuses one record and not the whole plan. `FetchSync` gives the error unchanged.
  - `Base` names the main that the advice of a refusal points to: `origin/main` for `FetchSync`, and `main` for `LocalSync`. So a PR-keyed record at `local` gets the advice to start from `main`.
  - Pinned by `TestTrainAtLocalSourceFetchesNothingFromOrigin`, `TestTrainAtLocalSourceRefusesARecordWhoseHeadTheHubDoesNotHold`, `TestTrainAsksThePortForTheMissingHeadAndTheBase` and `TestTrainRecordAtLocalSourceAdvisesLocalMainForAPRKeyedRecord`.
- **`PRHost.Spend`.** The host decides what happens to a record that has landed. `GhHost.Spend` removes the record file. `RecordHost.Spend` keeps it, so the release can read the `landed_local` mark. Pinned by `TestHostSpendRemovesTheRecordAtGitHubAndKeepsItAtLocal`.
- **`RecordHost`.** It is the `PRHost` of the local train. `Ready` lists the console records that have no `landed_local` mark.
  - `Close` writes the mark and the head of main into the record (`DeliverableRecord.Landed`). It ignores the body.
  - `Comment` writes the brief to `deliverable-<ref>.brief.txt` beside the record.
  - `State` gives `OPEN` or `LANDED_LOCAL`. `OpenBatches` and `HeadOID` give nothing.
  - At `local`, `Train.spend` removes no record, and `consoleRecords` skips a landed record. So the release can read the mark.
  - Pinned by `TestRecordHostCloseMarksLandedLocal`.
- **The record by branch.** `SourceConsoleBranch` is a console record with `Branch` and no `PR`. `BranchRef` gives it a stable negative reference. So each map and list of the engine that a number keys takes it beside the PR numbers.
  - `BranchRecordPath` gives the file `deliverable-branch-<slug>-<digest>.json`.
  - The composed commit has the subject `evolve-branch <branch>: integrate` and the line `Source-Branch: <branch>`. `OwnsMessage` reads that line for the landed check.
  - `Train.RecordBranch` reads the commits from `refs/evolve/main` to the branch. It refuses a merge commit, a commit that changes nothing and a change with no net diff. It writes the record through the same `Binder` as `Train.Record`.
  - `FindConsoleRecord` finds a record by either kind of reference. `Refusal` and `Ejection` carry the `Branch`, so their text names it.
  - Pinned by `TestBranchRecordValidatesTheKeyOfABranchUnit`, `TestTrainRecordBranchWritesTheBranchKeyedRecord` and `TestTrainRecordBranchRefusesAMergeCommit`.
- **Limits.** The verdict record of a red base stays until an operator deletes it or lands a fix with `--main-red-fix`.
  - `evolve integration verify` (slice S4) is the verb that runs it again.
  - The step lines still say "batch PR #N", and N is the batch index.
  - A reference that is a branch shows as a negative number in `landed:` and in a step line.

## The enforce path and the verdict records at the local source (ADR-0177, slice S3e)

Spec: [local-first-s3](../local-first-s3.md), decisions S3-D17 to S3-D21.

- **`Repo.ResolveMain`.** It is the one call that gives the enforce path and the held base the main source. It runs `mainsource.ResolveWith` over `Repo.Git`. A `GitError` with an exit code and no cause reaches the resolver as that exit code. The resolver reads the exit code 1 of `git config` as "no value".
- **One resolve for each pool.** `productionDriver` calls `Repo.ResolveMain` once. It gives the `Main` to the held base, to `LaneBatcher.Main` and to `PlaneOf(repo, main)`. These consumers never resolve the source again, so a pool keeps the source that it was admitted with (S3-D30). Pinned by `TestPoolAdmittedAtGithubKeepsGithubWhenTheDeclarationFlipsToLocal`.
- **`LaneBatcher.cut`.** At `local`, it cuts the batch from `refs/heads/main` with `Repo.CutFromRef` and runs no fetch. At `github`, it fetches `origin main` and cuts from `refs/remotes/origin/main`, as before. It reads `LaneBatcher.Main`. Pinned by `TestLaneBatcherCutAtLocalCutsFromTheLocalMainWithNoFetch`.
- **`PlaneOf`.** At `local`, it returns `SyncCurrent` and runs no git command that talks to a remote. It reads the `Main` that the caller passes. Pinned by `TestPlaneOfAtLocalIsCurrentAndRunsNoRemoteCommand`.
- **`Driver.Source`.** The loop sets it from the resolver. `admitStage` refuses the stage `enforce` with `ErrEnforceAtLocal` when it is `local`, before the rollout count, because the enforce merger pushes GitHub main. The loop reads that error as a refused enforce and holds the pool. Pinned by `TestEnforceStageAtLocalIsRefused`.
- **The strong-only read (S3-D20, R-S4.7).** `VerdictRecord.strong` is true for the profiles `batch`, `boundary` and `release`. `LocalCI.Read` returns `Absent` for a sound record of another profile. So `LocalCI.Watch`, `Record`, `RerunRecord` and `LocalPeek.Watch` never take a lane record as a verdict. A run then writes the `batch` record over the lane record. This is the one home of the rule (`TestLocalCIReadsOnlyStrongRecordsAsAVerdict`), and slice S4 uses it.
- **The landed check by content (local source).** The local batch replays each unit as new `integrate` commits. So a record can have all its change on main and still miss the trailer and patch-id check of `Repo.CheckLanded`. Two examples are the lower unit of a stack whose tip landed, and a unit that was recorded again after its content landed. The batch then applied the record again and ejected it.
  - `Train.landedOn` runs `Repo.CheckLanded` first. Only a `Sync` that implements the `contentLander` interface (`LocalSync`) then runs its `contentOnRef` check. `LocalSync` passes the call to `Repo.contentOnRef`, so the GitHub path does not change. A wrapper that embeds `LocalSync` keeps the check. A wrapper that does not implement the interface reads the patch-id only. Pinned by `TestPlanAtGitHubKeepsARecordWhoseContentIsOnMainButWhoseCommitsAreNot`, `TestPlanKeepsTheContentCheckForASyncThatEmbedsLocalSync` and `TestPlanReadsPatchIdOnlyForASyncThatDoesNotImplementTheContentCheck`.
  - **The rule.** `Repo.contentOnRef` in `landed.go` runs `git merge-tree --write-tree` of the head of the record and the ref. The record is landed when the merged tree is the tree of the ref. A conflict is not landed. A change of the record that is not on the ref makes the merged tree differ. So a record that landed in part stays open.
  - **Why this rule.** The merge of a head that main already holds changes nothing, and git proves it. No message is read. A patch-id compare per commit fails for a stack, because the tip replays the lower commit inside a larger change.
  - **The rule is strict.** A tip that later changes the same lines as the lower unit gives a conflict, and the lower unit stays open. A record that stays open by mistake costs one manual move. A record that lands by mistake loses a change.
  - `splitLanded` (the plan and the compose) and `landedOnMain` (the batch-start settle) both call `landedOn`. Pinned by `TestPlanAtLocalSettlesARecordWhoseContentIsOnMainAsLanded`, `TestSettleAtLocalMarksARecordWhoseContentIsOnMainAsLanded`, `TestPlanAtLocalKeepsARecordWithOneChangeBeyondMainOpen`, `TestPlanAtLocalKeepsARecordThatChangesWhatMainChangedDifferentlyOpen` and `TestPlanAtLocalSettlesTheLowerUnitOfAStackAfterItsTipLanded`.
- **The lane record (S3-D21).** `WriteLaneRecord` writes a green record with the profile `lane` to `<evolve dir>/local-ci/<commit>.json`. It links the staged file into place, so an existing record stays and the call returns `false`. It refuses a name that is no object id, a record with no tier and a red tier. `publishVerdict` is the one writer of both kinds of record.

## The enforce journey

- **The enforce journey (card §11, §12).** `TestEnforceJourney_Section11` drives a fully wired `EnforceActor` on a real git repository and a bare origin. `Missing()` is empty. A fake CI gives the verdict. The subtests cover rows 3, 5 and 5b.
  - Row 2 to 4: a fast-forward and a requeue with a brief. Row 3: a red batch lands nothing. Row 5: a recompose after main moved. Row 5b: a stop at `MaxMoves`+1 moves.
  - `Merger.land` wraps `ErrMainMoved` when main moves `MaxMoves`+1 times. The row 5b subtest runs through the driver. `EndWave` returns the error, the member stays pending and the record holds one `flush` failure.
  - `TestEnforceJourney_FastForwardsCleanMemberAndRequeuesConflict` holds row 2 to 4. `TestEnforceJourney_Row9_TheDriverAloneWritesEndedAtEnforce` and `TestEnforceJourney_Row10g_AConsolePRRecordedTwiceKeepsTheSecondRecord` cover rows 9 and 10g.
  - Row 10h is `TestWriteOnce_TheReplacePolicyStillReplacesAfterTheDefence`.
  - Rows 1, 7, 10, 10b, 10d, 10e, 11 and H6.0 to H6.4 keep their own tests (`TestDeliveredState_EachReaderHandlesIt`, `TestLaneIdentity_*` in `cmd/evolve`, `TestWriteOnce_*`, `TestDriverAdmits_*`, `TestPromoter_Promote_*`, `TestDriverGate_*`, `TestRolloutCount_*`).
  - The open rows are in the [delivery note of the card](../integration-driver-enforce.md).
