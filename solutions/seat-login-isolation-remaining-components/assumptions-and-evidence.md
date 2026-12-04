# Assumptions and Evidence — Seat-Login Isolation Remaining Components

## Assumptions

- **A1 (operator-stated):** Design option C (isolated seat directory plus narrow `setup-token`) stands as the chosen architecture (`docs/plans/seat-login-isolation-2026-11.md:91`, operator answers Q2 on 2026-11-05 and Q1 on 2026-11-06).
- **A2 (operator-stated):** The consumed master item `sandboxed-seats-cannot-save-a-refreshed-login` already tracks the overall decision, and remaining work requires per-component tracking (`.evolve/inbox/consumed/2026-11-05T07-27-07Z-sandboxed-seats-cannot-save-a-refreshed-login.json:10`).
- **A3 (repo-policy):** No autonomous lane can edit protected paths under `go/internal/adapters/sandbox/` or run `Denied` auth verbs (`evolve auth seat-token set`), so those steps require `console-manual` routing (`docs/architecture/adr/0163-a-seat-holds-a-narrow-token-in-its-own-directory-and-the-token-file-is-the-stage.md:34`, `go/internal/guards/integrity_surface.go`).
- **A4 (operator-stated):** One live wave longer than 24 hours without an operator `/login` or seat auth error remains the terminal proof for G1 and G3 (`docs/plans/seat-login-isolation-2026-11.md:148-154`).

## Evidence

- **E1:** 5 of 9 plan components (L0, L1, L4, L5, L6) have landed on `main` across PRs #1317, #1361, and #1375 (`docs/plans/seat-login-isolation-2026-11.md:180-186`).
- **E2:** Four components remain incomplete: L2 (live proof across expiry, not started), L3 (sandbox deny contract row and Keychain secret check, partial), L7 (boundary `seat-token set`, partial), and L8 (auth errors by place, not started) (`docs/plans/seat-login-isolation-2026-11.md:182-188`).
- **E3:** Prior to isolation, 274 auth errors occurred across 21 days (264 in 7 clusters from 2026-11-02 to 2026-11-05): 173 in lanes (`worktrees/cycle` or `runs/cycle`), 88 in console trees, and 13 elsewhere (`docs/research/claude-login-split-2026-11.md:43,60`).
- **E4:** Both `docs/architecture/adr/0163-a-seat-holds-a-narrow-token-in-its-own-directory-and-the-token-file-is-the-stage.md:3` and `docs/architecture/seat-login.md:3` carried `Proposed` status from 2026-11-06 despite active implementation on `main` (`docs/plans/seat-login-isolation-2026-11.md:190`).
- **E5:** `go/cmd/evolve/cmd_auth.go` implements L0 (`evolve auth store-times`), and `go/cmd/evolve/cmd_auth_seat_token.go` implements L4/L7 verbs (`evolve auth seat-token set` and `clear`) with `liveRunsOf` boundary enforcement (`go/cmd/evolve/cmd_auth_seat_token.go:67-70`).
- **E6:** `go/internal/bridge/seat_launch.go:40-77` implements `resolveSeat` (`--seat-token-file` override, `seat_token_refused` exit 88, `RequireSandbox = true`), and `go/internal/adapters/sandbox/stored_login_test.go:10-69` tests `OmitStoredLogin` and `MaskFiles` profile generation.
- **E7:** No test in `go/internal/adapters/sandbox/` executes a real sandboxed cell against `~/.claude/.credentials.json` for `Operation not permitted` or tests a mutant that removes the deny (`docs/plans/seat-login-isolation-2026-11.md:115,183`).
- **E8:** `docs/operations/seat-token-runbook.md:16-43` defines the 8-step operator sequence for L7 (`--seat-token-file` smoke, `loop-stop --wait`, `seat-token set`) and L2 (`evolve auth store-times` across a >24h wave).
- **E9:** `go/internal/agentclass/table.go` marks `auth seat-token` as `Denied` (`Class D`) to agents, and `go/internal/core/build_handoff_floor.go:76` blocks autonomous edits to protected sandbox surfaces.
