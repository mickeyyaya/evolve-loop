# Build Explanation — Cycle 2714

## Build Binding
- Cycle: 2714
- Base SHA: 905d4babfd9f47e9bf8734fe8ac168cd47717b12

## Summary
The scout persona follows the persona standard of step P2 of the persona diet. The persona has no loud capital, and every instruction is a short bullet.

## Rationale
Cycle 2691 built the same rewrite. Its build failed on whole-package runs of old acs packages. This build keeps the rewrite and edits no old pin. It changes the persona so that the unedited pins of go/acs/cycle412 and go/acs/cycle419 pass. The persona now has 166 lines. It keeps the anchors that those pins read: the cache lookup section, the deadlines, the gate heading and the eval materialization gate.

## Changed Areas
- `agents/evolve-scout.md` — shorter instructions as sub-bullets, no loud capital, one headless line, and a closing checklist as the last section.
- `agents/evolve-scout-reference.md` — same rule set, with a table of contents.
- `agents/evolve-scout-scan.md` — same rule set.
- `docs/plans/persona-diet-2026-11.md` — the after row of the scout persona records 0 loud capitals and 166 lines. The runtime measures stay pending the 10-cycle window.
- `.evolve/evals/persona-diet-p2-scout.md` — the graders of this step. Each runs one named package or test.
- `go/acs/cycle2714/predicates_test.go` — the predicates of this step.
- `docs/private/research/archived-2026-11-29/superseded-predicate-packages/cycle2691/predicates_test.go` — the archived predicates of cycle 2691, which a whole-package run no longer reads.
- `docs/private/research/archived-2026-11-29/unshipped-build-explanations/cycle-2691-01m8hmk2j0whk7s7n8sh303d09.md` — the archived explanation of the unshipped cycle 2691 build.

## Design Decisions
Splitting dense steps into sub-bullets satisfies both the diet and the old line-floor pins, without a padded or weakened pin. Archiving the cycle 2691 package, never deleting it, follows the rule that documents are archived.

## Verification
`evolve acs suite --cycle 2714` reports verdict PASS with green=283 and red=0. The router, prompts, explanationdocs and phasecoherence packages pass with `go test -count=1`.

## Compatibility
The report sections, the header lines, the six gate names, the frontmatter and the challenge token stay. The scout report parser reads the same fields.

## Limitations
The after reading of ship rate, retries, contract blocks and tokens needs 10 cycles. Those cycles must run after this change.
