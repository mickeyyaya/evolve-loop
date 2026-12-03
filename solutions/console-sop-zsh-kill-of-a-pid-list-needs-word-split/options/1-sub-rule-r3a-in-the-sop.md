# Option 1 — Add sub-rule R3a beside R3 in the SOP

Citations: [assumptions-and-evidence.md](../assumptions-and-evidence.md).

## What changes
The SOP gets a sub-item R3a under R3. It states the zsh word-split rule with the `${=PIDS}` form. It tells the console to confirm that no process of the killed tree remains. It links the incident record (E1, E2).

## Causal chain to the goal
The console reads R3 before a state-changing command (A1). R3a sits in the same place, so the console splits the list and checks the tree. The kill then reaches the whole tree, and no orphan keeps the load high.

## Expected effect, cost and time-to-effect
The batch 4 and 5 failure class (E1) does not repeat when the console follows the rule. Cost: one edit, one cycle. The effect starts at the next console session.

## Risks
- The console skips the rule. Early detection: the next incident record names the same class.
- A later renumber breaks citations (A2). The sub-item form avoids it.
