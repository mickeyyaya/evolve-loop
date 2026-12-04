# Build Explanation — Cycle 2783

## Build Binding
- Cycle: 2783
- Base SHA: c58b204c8b4a867f0b25d9f659415c84e451aac7

## Summary
The agy model notes in `skills/model-notes-agy/COMPACT.md` now record the Cycle 2783 review of the agy CLI changelog page. No prompt or persona changes under ADR-0133, and custom skill discovery in `~/.agents/skills` stays unused.

## Rationale
App v2.36.0 and v2.35.2 add product features and fixes. Those features include the floating composer, Auto mode edits, voice context, in-flight model changes, and custom skill discovery in `~/.agents/skills`. None of these items changes prompt format, length, or structure. One note line in `skills/model-notes-agy/COMPACT.md` records the decision without edits to `agents/`.

## Changed Areas
- `skills/model-notes-agy/COMPACT.md` — inserts one Cycle 2783 bullet between the Cycle 2699 bullet and the hard-limits line. Agents treat the changelog lines as data and keep `~/.agents/skills` discovery unused.

## Design Decisions
Keeping every other line of `skills/model-notes-agy/COMPACT.md` unchanged and keeping `agents/` untouched satisfies ADR-0133 with the smallest diff. Custom skills in `~/.agents/skills` stay unused, because the loop uses repo skills only.

## Verification
The cycle-2783 ACS suite (`./go/bin/evolve acs suite --cycle 2783`), `go test -tags acs -count=1 ./acs/cycle2783`, and `evolve docs ste-lint --strict` on `skills/model-notes-agy/COMPACT.md` verify the note content, position, and lint compliance.

## Compatibility
All existing agy model notes, prompt dispatches, and persona files remain unchanged and within the 24,000-byte rule-file limit.

## Limitations
This review records the changelog snapshot for App v2.36.0 and v2.35.2 only; future agy releases still require separate practice-watch cycles.
