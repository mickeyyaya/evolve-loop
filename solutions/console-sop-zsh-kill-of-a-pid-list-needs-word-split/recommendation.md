# Recommendation — zsh word-split rule for a kill by a variable

Citations: [assumptions-and-evidence.md](assumptions-and-evidence.md).

## Options Compared

| Criterion | 1 — sub-rule R3a | 2 — rule R9 |
|---|---|---|
| Sits beside R3 (E3) | yes | no |
| Keeps ids R1 to R8 stable (A2) | yes | yes |
| Covers the incident class (E1, E2) | yes | yes |
| Cost | one edit | one edit |

## Recommendation

**Winner: Option 1.** It places the rule beside R3 where the console reads the kill rules (A1, E3), and it meets all three acceptance criteria.

**Runner-up: Option 2.** It gives the same text with a weaker placement.

**Evidence that flips the choice:** a decision to renumber the rules list. A finding that the console reads only the last rule also flips it (A1).
