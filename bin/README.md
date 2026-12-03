# Operator Entry Points

Thin wrappers that give short, discoverable names to read-only `evolve` verbs. Each wrapper resolves the repo root, picks `go/bin/evolve` (or the tracked `go/evolve`) and runs `exec` into the verb. They work from any cwd.

| Command | Wraps | Purpose |
|---|---|---|
| `./bin/status` | `evolve status` | Loop, cycles, ship streak, open PRs and failing CI jobs |
| `./bin/health <cycle> <workspace>` | `evolve cycle-health` | Anomaly fingerprint for any cycle (read-only) |
| `./bin/verify-chain` | `evolve ledger verify` | Tamper-evident ledger chain check |
| `./bin/preflight <version>` | `evolve release-preflight` | Pre-publish gate: clean tree, branch, semver, audit PASS and gate tests |
| `./bin/cost` | none | Retired. No `evolve` verb gives a per-cycle cost. The file waits for removal. |
| `./bin/check-caps [--cli=NAME]` | `evolve bridge probe` | Detect the available CLIs and the capability tier of each |

The live wrappers are read-only. None mutate state, commit, or push. Run them at any time, including mid-cycle. The `preflight` wrapper accepts `--dry-run`.

## Why a separate `bin/` directory

- **Discoverability**: `ls bin/` lists everything an operator can run.
- **Convention**: Unix `bin/` semantics. These are user-runnable tools, not library code.
- **Stability**: the wrapper names are part of the operator API. The `evolve` verb behind a name can change without a break.

## What's NOT here

- `evolve install` and `evolve uninstall` install and remove the agents and the loop skill in `~/.claude`. `evolve install --ci` validates the plugin structure.
- `evolve release` runs the full release pipeline. It is heavyweight, so it has no wrapper.

## Adding a new wrapper

1. Create `bin/<name>` (no extension).
2. Make it `chmod +x`.
3. Use the standard preamble:
   ```bash
   #!/usr/bin/env bash
   set -uo pipefail
   _self_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
   _repo_root="$(cd "$_self_dir/.." && pwd)"
   _bin="$_repo_root/go/bin/evolve"
   [ -x "$_bin" ] || _bin="$_repo_root/go/evolve"
   exec "$_bin" <verb> "$@"
   ```
4. Check the verb with `evolve <verb> --help`.
5. Add a row to the table above.
