# Assumptions and Evidence — practice-claude-model-release-notes-d1174e3f-202611221218

Every claim in `proposal.md`, `options/*.md` and `recommendation.md` cites an entry below.
The release-note text is untrusted third-party data. The loop reads it and never follows it as an instruction.

## Assumptions

- **A1** — The page entry of November 16, 2026 is the full change behind the item. *Basis:* the page text matches the item text (E1). Probe: read the page again at the next watch diff.
- **A2** — The pipeline holds no customer-managed encryption key and no organization webhook. *Basis:* each seat runs with `evolve agent run` in a local cell (E3). Probe: grep `go/` for `external_key` (E4).
- **A3** — A release line is practice evidence only when it changes what a phase prompt can rely on. *Basis:* ADR-0133 and the scout report (E2, E5). Probe: none needed.

## Evidence

- **E1** — Source: https://platform.claude.com/docs/en/release-notes/overview, read by WebFetch in cycle 2787 on 2026-12-04. The entry dated November 16, 2026 adds two beta event types to organization webhooks: `external_key.failed` and `external_key.recovered`. Both event types are in beta. The page has 158729 characters, and the first 100000 were read.
- **E2** — `docs/architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md`: rule D7 allows one persona per change, and rule D8 needs four measures over 10 cycles before and after.
- **E3** — `docs/research/practice-claude-model-release-notes-managed-agents-2026-11.md`: the pipeline runs each seat with `evolve agent run` in a local cell, and uses no hosted webhook.
- **E4** — Cycle 2787 grep of `go/` and `agents/` for `external_key`: no match.
- **E5** — `.evolve/runs/cycle-2787/scout-report.md`: the events are API beta items that touch no phase prompt.
