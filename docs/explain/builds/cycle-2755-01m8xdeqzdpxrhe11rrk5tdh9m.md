# Build Explanation — Cycle 2755

## Build Binding
- Cycle: 2755
- Base SHA: d27b15aec4c9906782915eaaaafbce4978908389

## Summary
The console check-in SOP now has rule R3a. It tells the console to split a process-id list with `${=VAR}` in zsh, and to confirm that no process of the killed tree remains.

## Rationale
In local batches 4 and 5, an unquoted zsh variable that held many process ids was not split. The kill missed the tree, and the orphan make tree kept the host load high. The rule sits beside R3, which already holds the other zsh rule.

## Changed Areas
- `docs/operations/console-checkin-sop.md` — adds sub-rule R3a under R3, with the `${=PIDS}` form, a check that no process remains, and a link to the incident record.
- `solutions/console-sop-zsh-kill-of-a-pid-list-needs-word-split/assumptions-and-evidence.md` — lists the assumptions and the evidence that the options cite, so each claim has a source.
- `solutions/console-sop-zsh-kill-of-a-pid-list-needs-word-split/options/1-sub-rule-r3a-in-the-sop.md` — the chosen option: a sub-rule beside R3.
- `solutions/console-sop-zsh-kill-of-a-pid-list-needs-word-split/options/2-new-numbered-rule-r9.md` — the rejected option: a rule at the end of the list, far from R3.
- `solutions/console-sop-zsh-kill-of-a-pid-list-needs-word-split/recommendation.md` — compares the two options and names Option 1 as the winner, because it sits beside R3.

## Design Decisions
R3a is a sub-item of R3. A numbered rule inserted after R3 renumbers R4 to R8, and other documents cite those ids. The rejected option puts a new rule R9 at the end of the list, which renumbers nothing but sits far from R3.

## Verification
`evolve docs ste-lint --strict` on the SOP reports 0 findings. The placement check finds the `${=` line between R2 and R5.

## Compatibility
No rule id changed.

## Limitations
The rule does not add a verb that kills a process tree. It gives a manual check only.
