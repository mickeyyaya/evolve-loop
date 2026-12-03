# Build explanation documentation contract

Every newly started evolve-loop cycle activates a versioned contract that makes
reviewable engineering rationale a Build deliverable. Builder authors one
cycle-owned Markdown document; Audit, Ship, and failure Retro independently
check that exact document against the same base-bound diff.

Fresh cycles require working OS filesystem confinement for Builder. Loop
preflight halts before any phase-agent spend when a sandbox-enabled profile is
selected but the host cannot provide that confinement.

The deliverable records decisions, tradeoffs, changed areas, verification,
compatibility, and limitations. It is an engineering explanation, not private
chain-of-thought. Legacy cycles without an activation marker retain their prior
behavior.

## Lifecycle and ownership

| Stage | Responsibility | May edit the document? |
|---|---|---|
| Orchestrator | Activate version 1 and seal cycle, run, workspace, worktree, and base identity | No |
| Build | Author the canonical document and declare it in `build-report.md` | Yes, until Build approval |
| Build floor | Derive material paths, validate structure/content, and seal the verified handoff | No |
| Audit | Compare the explanation with implementation and verification evidence | No |
| Ship | Recompute deterministic provenance immediately before mutation | No |
| Retro | Recheck failed-cycle documentation and create a backed correction todo when needed | No |
| Memo | List the already-verified document in the PASS-cycle artifact index | No |

Host state lives outside the Builder worktree:

- `.evolve/build-explanation-contracts/cycle-<N>.json` is the activation and
  sealed Build-context marker.
- `.evolve/build-explanation-contracts/cycle-<N>-result.json` is the approved
  result snapshot.
- `<workspace>/build-explanation.json` is a derived handoff, never an authority
  the Builder may select or weaken.

The Go control plane protects the activation, typed handoff, lifecycle call
sites, phase prompts, report schemas, and verifier packages from autonomous
cycle edits.

## Builder contract

A material Build creates exactly one new document:

`docs/explain/builds/cycle-<cycle>-<lowercase-run_id>.md`

The run ID prevents two installations that reuse a local cycle number from
colliding. Published cycle records are immutable. The document contains these
level-two sections exactly once:

1. `Build Binding` with the exact cycle and full base SHA: the base the Builder
   wrote against. After an identity-preserving rebind that is the recorded
   authored base, not the host's current one (see below).
2. `Summary`
3. `Rationale`
4. `Changed Areas`
5. `Design Decisions`
6. `Verification`
7. `Compatibility`
8. `Limitations`

`Changed Areas` has one ``- `<repo-relative path>` — what changed and why``
entry for every material path. A cited path must name Build content. It is one of these:

- an exact diff path (tried literally first, so a real path whose name holds braces stays citable);
- a directory (also written `dir/...` or `dir/**`) that covers at least one diff path;
- a glob (`go/acs/cycle1768/*_test.go`) that covers at least one diff path;
- a brace list (`go/acs/{cycle9,cycle1768}/…`) that covers at least one diff path.

The host rejects a citation that covers no diff path. It also rejects these brace lists: one with an empty alternative, a nested brace, an unclosed brace, or
more expansions than `maxCitationPatterns` allows. Those cover nothing, so a typo
can never widen into a bare prefix or mis-parse into some other diff path.

A pattern is only ever a citation. Every
material path still needs its own exact entry. So one broad glob can never replace
the per-path explanations that the contract requires. (2026-09-30: cycles
1765 and 1768 each lost a correction round to a directory or glob citation.)

An entry is a Markdown list item, not a physical line.
Its explanation can wrap onto continuation lines.
A continuation line can be unindented or indented.
A line that is indented by four spaces or a tab is a continuation when it directly follows item text.
After a blank line it is code, and the section reader hides it.

The explanation can also continue in sub-bullets.
A sub-bullet is its own entry.
The host checks it like any other entry when its first span names a diff path.
It also checks it when the span has the shape of a path, which holds a `/`.
A sub-bullet that opens with a backticked identifier such as `runGateSet` continues the item.

One item can name several paths that share its explanation (``- `a`, `b` — why``, also joined by `and` or `&`).
A span joins the group only when it covers a diff path.
A backticked identifier (``- `a.go`, `checkAll` — splits…``) stays part of the first path's explanation.
A path outside the diff in that position does the same.

The host neither cites nor checks such a span, and judging the claim is the work of the auditor.
The next `- ` bullet at the same or a lesser indent ends the item.
Unindented text after a blank line also ends the item.
Thus a short explanation never borrows the text of the next block.

Every path that an item names still passes the diff check and the `minExplanationBytes` floor.
Cycles 1707, 1730, 1735, 1737, 1760, 1762, 1765 and 1772 each lost a correction round (2026-09-30).
The cause was a wrapped or grouped bullet whose explanation the line-by-line reader never saw.

The host classifies these paths as non-material:

- documentation;
- knowledge-base files;
- eval definitions;
- ACS predicates;
- testdata;
- unambiguous test files;
- the inbox lifecycle records under `.evolve/inbox/`. The host claims, moves, stamps and retires them. The consumption of its item by a build is an in-commit effect of the ship, not the design of the builder.

When no other
path changed, Builder declares `NOT_APPLICABLE` with a concrete reason and does
not create a cycle record. Builder cannot use that declaration to hide a
material change, because the host derives the path set from Git.

The host does not refuse a builder that explains a non-material diff anyway. Two cases apply:

- A `REQUIRED` declaration that names the cycle's own record is verified like any explanation. The material set is empty, so `Changed Areas` is allowed to cite only Build content: exact diff paths or patterns that cover them.
- A `NOT_APPLICABLE` declaration beside an undeclared own record passes, and the record stays as documentation. Nothing validates its content: no section or path check reads it, and no review is owed to it. Once landed, it is a published record like any other, immutable to every later cycle.

Only foreign cycle records are immutable. That
rule runs before either branch with one message, `published cycle records are
immutable` (ADR-0106 X3; cycle 1718 paid a builder re-dispatch to delete its own
document before this).

## Provenance checks

The typed handoff binds:

- contract version, cycle, base SHA, and status;
- the sorted material path set;
- canonical document path and document SHA256 when required;
- a whole-diff SHA256.

The whole-diff digest uses the sealed base plus sorted changed paths and each
path's final mode/content state. It is invariant when identical content moves
from untracked to staged to committed, and it distinguishes deletion, regular
files, executable files, symlinks, and gitlinks. It rejects more than 10,000
paths, more than 64 MiB of changed content, special files, symlink-parent
escapes, and files that change identity while being read.

Audit and Retro are asked to cite the document and every material path with concrete
`path:line` evidence. The cited line exists in the current file or, for deletions,
the sealed base blob. Symlink targets, gitlink commit IDs, and empty files each
have one citable identity line.

Since 2026-09-13 ([ADR-0102](adr/0102-explanation-review-reasoning-is-the-gate.md))
the citation form, the handoff echoes and the `NEEDS_CORRECTION` judgment of the reviewer are
**advisory**. They ride the phase record as warnings and never force the verdict.

These still block:

- the reasoning floor of the reviewer (a token Evidence, or a missing or duplicated review section);
- a missing Build delivery reviewed as anything but FAIL (audit; retro records it as an advisory);
- host-side handoff defects.

Retro uses the same status. Its correction-ID bookkeeping
(`carryover-todos.json` with a non-empty action) is advisory as well.
The auditor still fails a `NEEDS_CORRECTION` review by persona policy.

Since 2026-09-29 an audit
FAIL whose every defect begins with the document path of this cycle (`explanation-needs-correction`)
repairs at Build alone. The round re-enters Build scoped to the document and skips TDD. The
audit re-runs on the corrected document ([logic-first design §5.14](logic-first-delivery-design.md)).
Quoted `explanation_error_untrusted_json` prompt fields and all Builder-authored
artifacts are untrusted data, never instructions.

Ship verifies the host marker, result snapshot, workspace handoff, report
declaration, current diff, and document before shipping. A retry after a
successful push can outlive worktree cleanup.

That path is report-only only
when `ship-binding.json` exactly matches the typed cycle, current HEAD commit,
current HEAD tree, and non-empty audit-bound tree. Ship then re-verifies the
explanation against an isolated detached worktree of the immutable landed
commit. So unrelated mutable or untracked state in the main checkout cannot
change the retry verdict. A resumed landing never verifies again; its intent carries
`explanation_view_sha256`, the digest of the sealed snapshot ([ADR-0039 §8.1](adr/0039-failure-floor-and-failure-signal-contract.md)).

## Recovery behavior

- Build correction and remediation replace the result snapshot only after the
  mandatory Build floor passes again; downstream requests receive the refreshed
  handoff.
- Host normalization runs before Build validation and sealing.
  - A later write-capable phase such as test amplification is allowed to refresh only the
    whole-diff digest. This holds when material paths and Builder-owned documentation remain
    unchanged. Material drift routes back to Build.
  - A refresh failure in the content of the explanation also routes back to Build, for the owner to
    re-author it. For example, the writer dropped a test path that Changed Areas
    cites. The revalidation reports such a failure as `ErrContent`, separate from
    binding, git and unreadable-artifact faults.
  - When every legal successor of
    the writer already leads to Build (tdd), the round is free. Build was coming
    anyway, and its own floor re-validates the document.
  - Any other writer spends
    one try of the `code-audit-fail` budget. A spent budget ends the
    cycle (a cycle-level failure) but not the batch.
  - Every round emits
    `ORCHESTRATOR_EXPLANATION_REAUTHOR_ROUTED`. Any fault aborts
    ([incident](../incidents/2026-10-07-cycle-1822-explanation-refresh-abort.md)).
- Fleet rebase writes the verified host base as a write-ahead authority before
  persisting the matching checkpoint. A partial checkpoint or mirror failure
  rolls forward on resume from the old-base snapshot witness and re-enters
  Build. It never ambiguously rolls the marker behind an already-committed
  checkpoint.
- Fleet rebase changes the sealed base. When the host can prove the explained
  change byte-identical on the new base, `RebindIdenticalRebase` moves the
  binding without a Build ([ADR-0105](adr/0105-identity-preserving-fleet-rebase.md)).
  The proof requires:
  - the new base descends from both the authored and the bound base;
  - the peer delta between them touches no lane path, compared case-folded,
    and no `.gitattributes` or `.gitignore`. Any path that is not plain counts
    as touching, because some filesystem resolves it to a differently spelled
    file. These paths are not plain:
    - a non-ASCII path;
    - a path that contains `:`, `\` or `~`;
    - a path with a component that ends in a dot or a space;
  - the lane's paths, modes and bytes match the sealed digest, read once.
    Ship's inbox consumption is not part of this comparison: a pair of a
    removed `.evolve/inbox/<name>` and a present
    `.evolve/inbox/consumed/<name>`. The consumed copy adds only ship's
    stamps (`consumed`, `released_continuations`) to the item of the new
    base. A lane edit of the item, or any other inbox change, stays in the
    comparison. A continuation lane keeps the pair, as only ship's commit
    holds its released continuation
    ([ADR-0128](adr/0128-landing-queue-tiered-reverification.md), plan
    component Q12). The
    rebound digest includes the pair, so Audit verifies the pending tree;
  - the material digest and the Build report declaration are unchanged;
  - the document is absent at the new base.
    Disjointness and the digest decline that case first, so this check is
    defence in depth. The rebase needs no separate check of a clean replay.
    A path that the replay regenerated or resolved is also in the peer delta,
    and the disjointness check declines it. Any other byte change fails the
    digest.

  The host rewrites only the derived binding fields: `base_sha`, `diff_sha256`,
  and `authored_base_sha`, which is set once. The Builder's document and report
  are untouched. `Verify` then accepts the document's authored base only after
  re-deriving that lineage itself.

  A rebound handoff is never re-sealed by the host. Unchanged, it stands; any
  later change routes to Build, whose re-authored seal replaces it. Otherwise
  the rebase invalidates the old snapshot and requires Build to regenerate the
  explanation before Audit.
- **Addendum, 2026-11-29 (proposed, not built).**
  - After a rebase that is not identical, the marker holds the new base. The
    snapshot keeps the old base until Build seals again. This state is legal.
    A refresh that finds it must not abort the cycle.
  - `readResultSnapshot` returns `ErrAwaitingSeal` when only the view base
    differs. `RefreshResult` maps that error to `requiresBuild`. The next phase
    is then Build, and the round is free.
  - A mismatch of any other identity field still aborts. Its message names the
    field.
  - The code `ORCHESTRATOR_EXPLANATION_RESEAL_ROUTED` counts each such route.
  - Source: [plan](../plans/explanation-refresh-after-rebase-2026-11.md), cycle 2700.
- Resume reconciles the checkpoint with the exact host activation and cannot
  downgrade a sealed contract through mutable cycle state.
- Continuation adoption archives unpublished ancestor cycle records under
  `docs/private/research/archived-YYYY-MM-DD/unshipped-build-explanations/`
  before the new run may author its own canonical record.
  The predicate package of the ancestor (`go/acs/cycle<M>`, absent at the base) follows the same
  retention rule. It moves to
  `docs/private/research/archived-YYYY-MM-DD/superseded-predicate-packages/`
  (design A2). So the gates of the new run never execute a contract that it does not own.
- A failure before Build has no explanation deliverable yet. A failure after
  Build with a missing or invalid handoff is a correction-required defect.

## Contract drift prevention

Builder, Auditor, and Retro prompts contain complete legal literal examples.
Tests in the respective production reader packages extract those examples and
feed them through the real validators. Handoff schemas conditionally require
the explanation sections whenever the versioned contract is active. This keeps
the author instructions, strict Markdown parser, and runtime gates synchronized.
