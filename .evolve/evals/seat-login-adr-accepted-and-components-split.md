---
score_cap:
  - criterion: "ADR-0163 reads Accepted on its Status line and keeps its Decision and Rejected sections"
    max_if_missing: 4
    evidence: "f=$(ls docs/architecture/adr/0163-*.md) && grep -qE '^- [*][*]Status:[*][*] Accepted' $f && grep -q '^## Decision' $f && grep -q '^## Rejected' $f"
  - criterion: "Each remaining component L2, L7, L3 and L8 has its own console-manual inbox item with acceptance lines, a fix and files"
    max_if_missing: 4
    evidence: "for id in seat-login-l2-live-proof-across-an-expiry seat-login-l7-set-the-holder-at-a-boundary seat-login-l3-contract-row-for-the-stored-login seat-login-l8-auth-errors-by-place; do f=$(ls .evolve/inbox/*-$id.json 2>/dev/null | head -1); [ -n \"$f\" ] && jq -e --arg id $id '.id==$id and (.acceptance|length)>=2 and .route==\"console-manual\" and (.files|length)>0 and (.fix|length)>0 and (.title|length)>0' $f >/dev/null || exit 1; done"
  - criterion: "The acceptance lines of each item carry the plan's red proof: L2 the Keychain mdat and file time, L7 the boundary set and the bad-holder refusal, L3 the Operation not permitted row and the mutant, L8 the fixture counts of F2.3"
    max_if_missing: 5
    evidence: "a=seat-login-l2-live-proof-across-an-expiry; b=seat-login-l7-set-the-holder-at-a-boundary; c=seat-login-l3-contract-row-for-the-stored-login; d=seat-login-l8-auth-errors-by-place; q() { f=$(ls .evolve/inbox/*-$1.json 2>/dev/null | head -1); [ -n \"$f\" ] && jq -e \"(.acceptance|join(\\\" \\\"))|test(\\\"$2\\\")\" $f >/dev/null; }; q $a mdat && q $b 'seat-token set' && q $b boundary && q $b refuses && q $c 'Operation not permitted' && q $c mutant && q $d fixture && q $d F2[.]3"
  - criterion: "The L3 item names the protected sandbox path and asks for an operator decision, so no lane edits go/internal/adapters/sandbox/"
    max_if_missing: 5
    evidence: "f=$(ls .evolve/inbox/*-seat-login-l3-contract-row-for-the-stored-login.json | head -1) && jq -e '(.protected_files|map(startswith(\"go/internal/adapters/sandbox/\"))|any) and ((.fix|test(\"operator decision\")))' $f >/dev/null"
  - criterion: "The plan has a Remaining components section that names the four item ids with their routes, and no stale sentence says ADR-0163 reads Proposed or that L8 has no item"
    max_if_missing: 5
    evidence: "p=docs/plans/seat-login-isolation-2026-11.md; grep -q '^## Remaining components' $p && for id in seat-login-l2-live-proof-across-an-expiry seat-login-l7-set-the-holder-at-a-boundary seat-login-l3-contract-row-for-the-stored-login seat-login-l8-auth-errors-by-place; do grep -q $id $p || exit 1; done; ! grep -qE 'ADR-0163 reads Proposed|This review did not change it|L8 has no item of its own' $p"
  - criterion: "The design card names the Accepted status on its status line"
    max_if_missing: 6
    evidence: "sed -n 3p docs/architecture/seat-login.md | grep -q 'Accepted'"
  - criterion: "The changed documents pass ste-lint strict"
    max_if_missing: 6
    evidence: "evolve docs ste-lint --strict docs/architecture/adr/0163-a-seat-holds-a-narrow-token-in-its-own-directory-and-the-token-file-is-the-stage.md docs/plans/seat-login-isolation-2026-11.md docs/architecture/seat-login.md"
  - criterion: "No file of the protected control plane or of the Go tree changed: the cycle is documents and inbox items only"
    max_if_missing: 3
    evidence: "base=$(git merge-base HEAD main); ! ( git diff --name-only $base; git ls-files -o --exclude-standard ) | grep -qE '^(go/|guidance/|agents/|skills/|[.]claude/)'"
---

# Eval: Seat login ADR-0163 Accepted and the four remaining components split

> Pins the document cycle of the inbox item `seat-login-isolation-remaining-components`. ADR-0163 still reads Proposed although the plan is decided and 5 of 9 components are on main. The plan names four components that are left: L2 (the live proof across an expiry), L7 (the `set` of the holder at a boundary), L3 (the contract row for the stored login) and L8 (count auth errors by place). Each gets its own inbox item with the acceptance lines of the plan section 6. The L3 item touches `go/internal/adapters/sandbox/`, a protected path, so it needs an operator decision and no lane edits it. Source: plan `docs/plans/seat-login-isolation-2026-11.md` lines 3, 106-124 and 190.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| adr-status | ADR-0163 Status line reads Accepted, other sections intact | 4/10 | `grep` on the ADR |
| four-items | One console-manual inbox item per component, each with acceptance, fix, files | 4/10 | `jq` over `.evolve/inbox/*-<id>.json` |
| red-proof | Each item carries the plan's red-proof words (mdat, boundary, Operation not permitted, mutant, F2.3) | 5/10 | `jq` test of the joined acceptance |
| protected-route | L3 item lists the sandbox path in `protected_files` and asks for an operator decision | 5/10 | `jq` over the L3 item |
| plan-section | Plan section names the four ids; the stale sentences are gone | 5/10 | `grep` on the plan |
| design-card | `seat-login.md` status line names Accepted | 6/10 | `sed -n 3p` |
| ste-lint | The three documents pass ste-lint strict | 6/10 | `evolve docs ste-lint --strict` |
| protected-negative | No file under `go/`, `guidance/`, `agents/`, `skills/` or `.claude/` changed | 3/10 | `git diff` deny-list |
