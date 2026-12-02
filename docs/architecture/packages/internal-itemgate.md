# internal/itemgate

> Design: [throughput-t4b.md](../throughput-t4b.md) (D1 to D4, D13 and D19). Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T4b. Shadow-stage rules: [shadow-stage-contract.md](../shadow-stage-contract.md). The adapter that calls it: [internal-itemgatereview](internal-itemgatereview.md).

## Purpose

`internal/itemgate` decides if a triage card has what a builder needs. It holds two rules. The spec rule needs acceptance lines, files and an interface. The size rule needs no more declared files than the cap. The package is pure. It reads no file, no clock and no policy.

## Design

- **`Judge(in Input, c Config) Decision`.** `Input` is a plain value: the acceptance lines, the item files, the interface entries, the card files, `IsDocument` and `ItemFound`. `Config` holds `MaxFiles`. The `Decision` holds one block for each rule, `Spec` and `Size`.
- **The size rule.** It counts the card files that `triagedecision.DeclaredFilePath` accepts. When the card has none, it counts the item files that the same function accepts and sets `Source` to `item`. It gives `size:files>cap` when the count is more than `MaxFiles`.
- **The spec rule.** It lists each reason that holds: `spec:no-acceptance`, `spec:no-files` and `spec:no-interface`. `spec:no-files` holds when the count of the size rule is 0, so both rules use one count. A card with no inbox item gets `spec:item-not-found`, and the rule does not send it back.
- **The interface.** An entry names one thing that the change adds or changes. It starts with a prefix: `go:`, `cli:`, `policy:`, `signal:` or `file:`, and it has text after the prefix. An entry with another prefix or with no text does not count. A code item needs one entry that is not a `file:` entry, because a file entry gives the place and not the change.
  - A document item needs one entry of any known prefix.
  - The adapter computes `IsDocument` with `config.DeliverableKindDocument`. This package cannot import `config`.
- **`AcceptanceLines`.** It counts the lines that are not blank. `evolve inbox lint` calls it, so the lint and the gate have one rule.
- **`DefaultMaxFiles`.** The default cap is 5 (spec D13). It lives here, not in the policy package. A change of the default then changes the decision version of the stage keys (shadow-stage contract E4). `policy` imports it.

## Invariants

- **The closure is `triagedecision` and its two leaves.** A non-test file imports only the standard library and `triagedecision`. A larger closure gives a new decision version at each commit of a dependency. The evidence of the stage then starts again. Pinned by `TestNonTestFilesImportNothingButTheStandardLibraryAndTriagedecision`.
- **Both stage keys name this one closure.** A change of the spec rule therefore also changes the version of the size key. The spec rule stays unchanged while the size shadow runs (spec, section 11).
- **`Judge` returns fresh slices.** A caller can change the reasons of one decision without an effect on the next. Pinned by `TestJudge_ReturnsFreshSlicesForEachCall`.
- **The decider never fails.** Each input gives a decision. An absent item is a value (`ItemFound` false), not an error.
