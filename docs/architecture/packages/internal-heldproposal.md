# internal/heldproposal

> Decision: [ADR-0157](../adr/0157-the-loop-works-its-own-code-a-narrow-fence-and-held-proposals.md). Design: [narrow-fence-and-held-proposals](../narrow-fence-and-held-proposals.md).

## Purpose

`internal/heldproposal` holds the rule, the record and the approval of a held proposal. A held proposal is a lane change that needs the operator before it lands. It changes a file on the fence, or it works an inbox item that routing sends to the console. The package decides nothing about the landing itself. The ship check in `phases/ship/held_proposal_gate.go` calls it, and the operator verb `evolve landing` writes the approval.

## Design

- **The rule.** `Decide` holds a change when `inboxbatch.ConsoleRouted` marks a claimed item as console-owned, or a changed path is on the fence. The routing predicate is the one home of the kind rule, so a `pipeline-*` item with `route: lane` lands as a normal PASS. It returns the sorted, unique reasons, for example `routed:kind:pipeline-repair (...)` and `protected:go/internal/guards/role.go`. `TestSharedRuleHasOnePredicate` pins that the package holds no copy of the `pipeline-` rule.
- **The hold set.** The hold set is the whole routing predicate, not only `pipeline-*`. It also holds `ref-state` items, `route: console*` items, and items whose declared `files[]` are on the fence. A `routed:mentions protected path` reason is by design. The ship gate judges the item surface with `guards.IsProtectedSurface`, the same judge that it applies to the changed paths.
- **The record.** `WriteRecord` writes `.evolve/landing/held/cycle-<N>.json`. The status is `would-hold` at `shadow` and `held-for-operator` at `enforce`. The record names the commit, the tree digest, the reasons and the two requirements: the operator approval and the adversarial audit.
- **The approval.** `WriteApproval` writes `.evolve/landing/approvals/cycle-<N>.json` with the cycle, the tree, the decision and the audit report. `Judge` approves only an `approve` decision of the same tree. Another tree or another decision word is `Pending`.
- **The terminal status.** The verb sets the record to `approved` or `rejected` (`StatusAfter`), so `evolve wave status` stops the listing and a second decision is refused. The ship accepts an approval only when a record of the same tree is `held-for-operator` or carries the matching terminal status.
- **The audit input.** At `enforce` the hold also writes `cycle-<N>.audit.diff` , the diff from the resolved base sha to the commit. It stores `Base`, `DiffSHA256` and `BuilderFamilies` in the record.
- **The audit report.** `cycle-<N>.audit.json` (`AuditReport`) and `cycle-<N>.audit.md` (the body) sit beside the record. The verdict is `PASS`, `FAIL` or `WAIT`. A `WAIT` report carries a typed reason (`floor_excludes_other_families`, `no_independent_route`, `builder_unattributed`, `seat_failed`, `port_not_wired`, `diff_missing`, `diff_mismatch`). `VerifyAudit` is the one check, and both `evolve landing approve` and the ship call it. A family is a model family (`bridge.ModelFamily`), not a CLI name: `claude` and `agy-claude` are one family.
- **The audit dispatch.** `internal/heldaudit` runs after the ship returns `HELD_FOR_OPERATOR` and the ship window and `ship.lock` are closed. `shipVerified` calls it, so both `ship.Run` and `ship.Phase.Run` reach it, and the dispatch is idempotent per tree. It resolves the route key `held-proposal-audit` (`cli_routing.agents`) and keeps only the candidates of another model family at the deep tier. It runs the `adversarial-review` persona on that route through `agentcmd.NewRouted`, and a typed `Admit` skips a first candidate of the builder family. If no candidate is left, the report is `WAIT`, and nothing starts.
- **The home.** Both directories are under `.evolve/landing/`, which is on the fence. The role guard denies a write there during a cycle, and a cell has a read-only repository.

The ship check runs in `worktreeShip.checkLanding`, after the committed-document and foreign-predicate checks and before any change to `main`:

1. It does nothing for a manual ship or at stage `off`. When the cycle is not known, it refuses at `enforce` and does nothing at `shadow`.
2. It reads the kinds of the items in `.evolve/inbox/processing/cycle-<N>/` and the changed paths of the landing.
3. At `shadow`, a held change lands. The ship writes the `would-hold` record and emits `SHIP_HOLD_SHADOW`. If the record write fails, the event carries `record_error`.
4. At `enforce`, an approved tree lands. A rejected tree stops with `HELD_PROPOSAL_REJECTED`. Any other held change writes the `held-for-operator` record and stops with `HELD_FOR_OPERATOR`. The commit stays on the lane ref.

The policy key is `held_proposals.stage` (`off`, `shadow` or `enforce`; default `shadow`). If the policy cannot be read, the check holds as at `enforce`.

The operator verbs:

- `evolve landing list` prints each record.
- `evolve landing approve --cycle N --tree SHA [--audit-report P] --operator` approves a held tree. It refuses in a process that does not hold the dispatch credential, whatever the credential stage. It also refuses with no `--operator`, no `held-for-operator` record or a different tree. It reads the audit report of the hold (`--audit-report` is optional but must name that file) and calls `VerifyAudit`. It refuses a report that is absent, is not PASS, names a builder family or did not run at the deep tier. It also refuses a report for another tree or diff, or with a body that differs from its digest.
- `evolve landing audit --cycle N` runs the audit dispatch of a held cycle again (the same function that the ship calls). It needs the dispatch credential.
- `evolve landing audit --waiting` retries each held cycle whose audit report is a WAIT with the reason `ship_window_held` or `port_not_wired`. It uses `heldaudit.Sweep`. A sweep skips each record while a live ship window or the `ship.lock` is held, and keeps the WAIT report. Otherwise it runs the same dispatch, which is idempotent per tree. It prints the counts retried, skipped and failed. The boundary runs it as an advisory step before the quality report, so a held audit gets a real report without an operator command.
- `evolve landing reject --cycle N --tree SHA --operator` rejects it.
- `evolve wave status` prints a `held:` line for each `held-for-operator` record, and its JSON has the `held` list.

## Invariants

- **Only the operator verb writes an approval.** `TestHeldApproval_OnlyTheOperatorVerbWritesAnApproval` (in `internal/guards`) closes the set of callers of `WriteApproval` to `cmd/evolve/cmd_landing.go`.
- **A cell cannot run the verb.** The verb refuses without the dispatch credential at each credential stage (`TestLanding_AProcessWithoutTheDispatchCredentialCannotDecide`). `landing approve` and `landing reject` are also class D verbs of the dispatch gate (`dispatch_gate_test.go`).
- **The approvals and the code are on the fence.** `TestLanding_TheApprovalsLiveOnTheFence` pins the two directories, this package, the ship check and the verb.
- **A held ship never moves `main`.** `TestWorktreeShipLand_AHeldShipNeverMovesMain` lands a protected change at `enforce` in a real repository and reads `main` after the refusal.
- **An approval lands only its tree.** `TestHeldProposal_AnApprovalLandsOnlyTheTreeThatItNames` and `TestJudge_OnlyAnApprovalOfTheSameTreeApproves`.
- **Each read failure fails closed.** `TestHeldProposal_EachReadFailureFailsClosed` covers the cycle state, the claimed items, the diff, the tree, the approval and the record write.

## Limits

- The audit seat has its own route key and no floor. The `adversarial-review` seat keeps the Claude floor (`cli_routing.floors.claude`). The route entry `cli_routing.agents."held-proposal-audit"` is a console step with operator approval.
- At `shadow` the ship does not dispatch an audit; the dispatch runs only for a `held-for-operator` hold.
- A lane still cannot claim a protected or `pipeline-*` item. The inbox item `held-proposal-lane-admission` builds the admission at `enforce`.
- The resume of a prepared landing intent runs no gate. An intent that was prepared at `shadow` lands after a flip to `enforce`. Flip the stage only at a wave boundary with no prepared intent.
- A manual ship (`--class manual`) skips the check. It is the console path, and it needs the commit-gate attestation of the tree.
