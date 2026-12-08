# Operator Entry Points

Thin wrappers that give short, discoverable names to `evolve` verbs. Each wrapper resolves the repo root, picks `go/bin/evolve` (or the tracked `go/evolve`) and runs `exec` into the verb. They work from any cwd.

| Command | Wraps | Purpose |
|---|---|---|
| `./bin/status` | `evolve status` | Loop, cycles, ship streak, open PRs and failing CI jobs |
| `./bin/health <cycle> <workspace>` | `evolve cycle-health` | Anomaly fingerprint for any cycle |
| `./bin/verify-chain` | `evolve ledger verify` | Tamper-evident ledger chain check |
| `./bin/preflight <version>` | `evolve release-preflight` | Pre-publish gate: clean tree, branch, semver, audit PASS and gate tests |
| `./bin/cost` | none | Retired. No `evolve` verb gives a per-cycle cost. The file waits for removal. |
| `./bin/check-caps [--cli=NAME]` | `evolve bridge probe` | Detect the available CLIs and the capability tier of each |

Read-only wrappers: `status`, `verify-chain`, `preflight`.

Their verbs are class A in the verb table (`evolve agent capabilities`), so they change no state, commit nothing and push nothing. Run them at any time, including mid-cycle. The `preflight` wrapper accepts `--dry-run`.

The other two are not read-only. `health` writes `cycle-health.json` into the workspace that you name. `check-caps` only looks the CLIs up on the path and changes nothing. The verb table classes `bridge probe` as D, so it stays out of the read-only list.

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
   [ -x "$_bin" ] || { printf '%s: no evolve binary at go/bin/evolve or go/evolve; run evolve rebuild\n' "$0" >&2; exit 127; }
   exec "$_bin" <verb> "$@"
   ```
4. Check the verb with `evolve <verb> --help`.
5. Add a row to the table above.
