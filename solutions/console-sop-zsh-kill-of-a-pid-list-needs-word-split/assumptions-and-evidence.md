# Console SOP zsh word-split rule — assumptions and evidence

Every claim in the options and the recommendation cites an entry here: `A<n>` for an assumption, `E<n>` for evidence.

## Assumptions

- **A1** — The console reads the SOP rules list before a state-changing command. A rule in that list reaches the console in time. Source: operator-stated (rule R3 of `docs/operations/console-checkin-sop.md` already holds the zsh `path` rule).
- **A2** — Other documents cite the rule ids R1 to R8, so a renumber breaks those citations. Source: synthesis; the sub-rule form avoids the risk.

## Evidence

- **E1** — In local batches 4 and 5, an unquoted zsh variable that held many process ids was not split. The kill missed the tree, and the orphan make tree kept the host load high. Citation: `docs/incidents/2026-12-01-local-batches-4-and-5-failed-to-land-s1c-1-on-a-loaded-host.md`.
- **E2** — zsh does not word-split an unquoted parameter by default. The `${=VAR}` form splits it. Citation: zsh manual, section "Parameter Expansion" (the `=` flag), checked 2026-12-03.
- **E3** — The SOP rule R3 sits in the rules list at `docs/operations/console-checkin-sop.md:37`. Rule R4 forbids a kill of the loop, so the new rule must cover a kill of other processes only.
