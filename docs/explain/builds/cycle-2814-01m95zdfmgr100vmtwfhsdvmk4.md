# Build Explanation — Cycle 2814

## Build Binding
- Cycle: 2814
- Base SHA: b57ddb67ce2b002672503769531add361a775f76

## Summary
The agy model notes gain one Cycle 2814 review bullet for the Gemini prompting-strategies guide. The bullet reads the source lines as data and records no persona change under ADR-0133.

## Rationale
Adding one bullet to the model notes satisfies the practice-watch acceptance criteria and avoids unneeded edits to persona files under agents/.

## Changed Areas
- `skills/model-notes-agy/COMPACT.md` — adds the Cycle 2814 review bullet between the Cycle 2812 bullet and the hard limits line.

## Design Decisions
The bullet cites the prompting-strategies URL at the link. It explains the Gemini 3 and 4 thinking text lines as data instead of copying the Cycle 2445 review. It states no persona changes under ADR-0133 because no prompt asks the model to print thinking steps. No other file changes.

## Verification
All five ACS predicates of cycle 2814 pass under go test with the acs tag. Strict STE lint reports zero findings on both documents.

## Compatibility
The notes stay under the 24,000-byte agy rule limit, and no agent persona file changes.

## Limitations
This change covers only the Gemini prompting-strategies practice-watch item and alters no runtime driver or prompt template.
