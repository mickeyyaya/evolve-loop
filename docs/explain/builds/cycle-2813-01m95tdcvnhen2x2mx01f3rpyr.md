# Build Explanation — Cycle 2813

## Build Binding
- Cycle: 2813
- Base SHA: 5ecdedc2c8d3bd7fa4e697f45745fe97d5b8276a

## Summary
The Claude model notes record the retirement of Claude Sonnet 4.5 and the removal of fast mode on Claude Opus 4.8. A research note records the release-note analysis as untrusted data and gives each core persona a no-change verdict under ADR-0133.

## Rationale
Putting the two model facts in the Claude model notes keeps family-wide API limits in one shared file and avoids edits to agent persona files.

## Changed Areas
- `skills/model-notes-claude/COMPACT.md` — drops `Sonnet 4.5` from the temperature watermark bullet and adds one bullet for Sonnet 4.5 retirement and one bullet for Opus 4.8 fast mode.
- `docs/research/claude-release-notes-sonnet-4-5-retirement.md` — records the live release-notes read at the link as untrusted data. It explains all changed line groups and gives each core persona a no-change verdict under ADR-0133.

## Design Decisions
Keeping `Opus 4.5` in the temperature watermark bullet reflects its scheduled January 22, 2027 retirement date while removing the already-retired `Sonnet 4.5`. No agent persona or Go production code changes.

## Verification
All ten ACS predicates in `go/acs/cycle2813` cover the model-notes edits and the research note. Strict STE lint verifies both changed documents.

## Compatibility
The Claude model notes remain 16 lines, within the 20-line limit, and keep every existing behavior bullet intact.

## Limitations
This update covers the Claude Platform release notes through December 4, 2026 and does not alter CLI routing or model fallback configuration.
