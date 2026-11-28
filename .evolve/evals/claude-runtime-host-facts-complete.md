---
score_cap:
  - criterion: "host facts section states that parallel shell calls share one working directory, once"
    max_if_missing: 5
    evidence: "[ \"$(sed -n '/^## Claude Code host facts/,$p' skills/loop/reference/claude-runtime.md | grep -ci 'share one working directory')\" = 1 ]"
  - criterion: "host facts section states that a monitored pipeline needs line buffering, once"
    max_if_missing: 5
    evidence: "[ \"$(sed -n '/^## Claude Code host facts/,$p' skills/loop/reference/claude-runtime.md | grep -ci 'line buffering')\" = 1 ]"
  - criterion: "host facts section states that the skill tool is system level, once"
    max_if_missing: 5
    evidence: "[ \"$(sed -n '/^## Claude Code host facts/,$p' skills/loop/reference/claude-runtime.md | grep -ci 'system level')\" = 1 ]"
  - criterion: "host facts section states that a commit hook can flag a -n option as a false positive, once"
    max_if_missing: 5
    evidence: "[ \"$(sed -n '/^## Claude Code host facts/,$p' skills/loop/reference/claude-runtime.md | grep -i 'false positive' | grep -c -- '-n')\" = 1 ]"
  - criterion: "claude-runtime.md passes ste-lint --strict with 0 findings"
    max_if_missing: 6
    evidence: "evolve docs ste-lint --strict skills/loop/reference/claude-runtime.md"
  - criterion: "the three existing host facts are kept"
    max_if_missing: 6
    evidence: "grep -q 'bypass-permissions confirmation dialog' skills/loop/reference/claude-runtime.md && grep -q 'message.model' skills/loop/reference/claude-runtime.md && grep -q 'evolve clihealth usage claude' skills/loop/reference/claude-runtime.md"
---

# Eval: claude-runtime.md holds every Claude Code host fact the guidance plan names

> Pins the four missing host facts of `skills/loop/reference/claude-runtime.md`
> (section "Claude Code host facts"): shared working directory of parallel shell
> calls, line buffering of a monitored pipeline, system level skill tool, and the
> `-n` false positive of a commit hook. Source: inbox item
> `claude-runtime-host-facts-complete`, cycle 2698. A document cycle: the graders
> are shell evidence commands, written RED-first; no Go predicate applies.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| fact-1 | parallel shell calls share one working directory | 5/10 | `grep -ci 'share one working directory'` in the section equals 1 |
| fact-2 | monitored pipeline needs line buffering | 5/10 | `grep -ci 'line buffering'` in the section equals 1 |
| fact-3 | skill tool is system level | 5/10 | `grep -ci 'system level'` in the section equals 1 |
| fact-4 | commit hook can flag `-n` as a false positive | 5/10 | `grep -i 'false positive' \| grep -c -- '-n'` equals 1 |
| ste | STE lint clean | 6/10 | `evolve docs ste-lint --strict` exits 0 |
| keep | existing three facts remain | 6/10 | three `grep -q` probes |
