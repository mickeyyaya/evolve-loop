# internal/treeidentity

> Spec: [throughput-t2a.md](../throughput-t2a.md) (10x T2a, §5.5, §7.2). Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T2a.

## Purpose

`treeidentity` decides if a lane that rebases to a byte-identical change can skip the composed re-check. The package is a leaf. It imports the standard library only, so its decision version does not move with unrelated edits (shadow-stage contract D6).

## Design

- **`Prove`** runs three git steps through the `Git` seam. It lists the paths of the audited change (`diff-tree base0 tree0`). It lists the paths that `main` moved (`diff-tree base0 base1`). It then asks `merge-tree` for the tree of the change on the new base. The result is one of `identical`, `shared-paths`, `tree-differs` and `error`.
- **Shared paths come first.** A clean merge of two hunks in one file passes the tree compare, but that change is not byte-identical. So two lists that share a path stop the proof before `merge-tree`.
- **`ScopeOf`** is the scope rule (D17). A change path under `go/` is a gap when the `test` gate and the scan of the ship test it with different reach. Gaps are non-`.go` files, `.go` files under `testdata`, files directly in `go/`, `go/vendor/` and `go/acs/regression/`. A path outside `go/` is never a gap.
- **`Decide`** returns `WouldSkip` only when the text proof holds, the tree proof is `identical` and the scope is `covered`. The stage never changes the decision. It changes only the action.
- **`Classify`** maps the fields of one decision to a class (§7.2). A red decision with `would_skip=true` and no known resolution is an `escape`, so the rule fails closed. The `stageevidence` scorer for the key calls it. The import runs from `stageevidence` to `treeidentity`, never the reverse.

## Invariants

- **A failed git step is never a skip.** Each failure gives the result `error` with a reason. Pinned by `TestTreeIdentity_AGitErrorRefusesTheSkip`.
- **A shared path refuses a clean merge.** Pinned by `TestTreeIdentity_ASharedPathRefusesACleanMerge`.
- **An extra path in the composed tree refuses.** Pinned by `TestTreeIdentity_AnExtraPathInTheComposedTreeRefuses`.
- **The text proof is part of the decision.** Pinned by `TestDecide_ATreeProofWithoutTheTextProofRefuses`.
- **The scope rule matches `changedpkgs`.** For each path under `go/`, a gap means that `PatternOf` and `FileToPackage` disagree or give the module root. Pinned by `TestTreeIdentity_TheScopeRuleAgreesWithChangedpkgs`. The test imports `changedpkgs` in a test file only.
- **The package is protected.** `ProtectedSurfaceManifest` has the row `/go/internal/treeidentity/`.

## Findings

- **Wave 194** (2026-12-01): the tree proof agreed with the text proof for each of the 13 green identity carries. The scope rule keeps the full re-check for two of them (cycles 2688 and 2709).
- **Slice 1 has no resolver.** A red decision is recorded with `resolution=unresolved`, so `Classify` counts it as an escape until slice 2 adds `Resolve`.
