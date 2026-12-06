# Build Explanation — Cycle 2812

## Build Binding
- Cycle: 2812
- Base SHA: 5ecdedc2c8d3bd7fa4e697f45745fe97d5b8276a

## Summary
The agy model notes gain one Cycle 2812 review bullet for App v2.38.0. The bullet reads the changelog lines as data and records no prompt or persona change under ADR-0133.

## Rationale
Adding one bullet to the model notes meets the practice-watch acceptance criteria and avoids edits to persona files under agents/.

## Changed Areas
- `skills/model-notes-agy/COMPACT.md` — adds the Cycle 2812 review bullet between the Cycle 2808 bullet and the hard limits line.

## Design Decisions
The bullet follows the Cycle 2783 and Cycle 2808 pattern and cites the changelog link as data. It names the new lines without copying changelog prose, and keeps scheduled automations unused because no LLM starts or directs another. No other file changes.

## Verification
All eight ACS predicates of cycle 2812 pass under go test with the acs tag, and strict STE lint reports zero findings on the notes.

## Compatibility
The notes stay under the 24,000-byte agy rule limit, and no agent persona file changes.

## Limitations
This change covers only the App v2.38.0 changelog watch item and alters no runtime driver or prompt template.
