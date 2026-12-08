# Build Explanation — Cycle 2847

## Build Binding
- Cycle: 2847
- Base SHA: f8277854b266e88423a3f036ed2d6846f5ee19e1

## Summary
A new solution deliverable reviews release 2.1.339 of the Claude Code changelog and states that no persona, prompt, or model note changes.

## Rationale
The practice watch filed the item. The acceptance asks for the lines to be explained as data. It also asks for a proposal under ADR-0133. A solution directory meets both the inbox acceptance and the registry contract.

## Changed Areas
- `solutions/practice-claude-code-changelog-b3aaf578-202612080621/proposal.md` — reads the link as untrusted data and groups the 123 bullet lines of 2.1.339. It explains the 15 seat lines and gives each core persona a no-change verdict.
- `solutions/practice-claude-code-changelog-b3aaf578-202612080621/assumptions-and-evidence.md` — records assumptions A1 to A5 and evidence E1 to E11.
- `solutions/practice-claude-code-changelog-b3aaf578-202612080621/options/1-no-persona-change-record-verdict.md` — strategy 1: keep all personas and model notes unchanged and record the dated verdict.
- `solutions/practice-claude-code-changelog-b3aaf578-202612080621/options/2-edit-personas-now.md` — strategy 2: edit personas now without a baseline, which breaks ADR-0133 D7 and D8.
- `solutions/practice-claude-code-changelog-b3aaf578-202612080621/options/3-reject-auto-mode-in-go-follow-up.md` — strategy 3: queue a Go check for the `auto` permission mode in a follow-up cycle.
- `solutions/practice-claude-code-changelog-b3aaf578-202612080621/recommendation.md` — compares the three strategies and selects Option 1 with flip conditions.

## Design Decisions
The proposal reads section `## 2.1.339` directly from the source link, not from the truncated inbox excerpt. All six core personas and `skills/model-notes-claude/COMPACT.md` stay unchanged. Milestone M2 (`evolve prompt stats`) has not shipped, so no 10-cycle baseline exists.

## Verification
`evolve solution check practice-claude-code-changelog-b3aaf578-202612080621 --project-root .`, `evolve docs ste-lint --strict`, and the six eval graders run on the solution directory, with no diff under `agents/`.

## Compatibility
No code, persona, profile, or model note file changes.

## Limitations
Releases older than 2.1.339 are out of scope. The effect of the 2.1.339 fixes on ship rate or tokens cannot be measured until M2 records a baseline.
