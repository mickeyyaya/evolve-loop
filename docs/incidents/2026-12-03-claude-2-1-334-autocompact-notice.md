---
schema: incident-record/1
id: 2026-12-03-claude-2-1-334-autocompact-notice
title: "Claude Code 2.1.334 showed an autocompact notice that wedged every claude-tmux seat"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# Claude Code 2.1.334 showed an autocompact notice that wedged every claude-tmux seat

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-12-03 Claude Code updated itself to 2.1.334 between 15:35Z and 15:48Z. The new version shows a notice that is titled "Autocompact now defaults to 400k tokens". The notice has three options and it appears after the trust prompt. The bridge took the cursor of the notice for the prompt of the REPL, sent the prompt text and pressed Enter five times. The pane stayed on the notice. In the boundary step `evolve selfheal propose`, 3 of 3 claude-tmux seats failed with exit 81 and fell back to agy.

This fix adds three rules to the manifest `claude-tmux`. The rules move the cursor to `Keep 1M` and confirm it. The fix also makes the boot wait refuse a pane that ends in a dialog footer.

## Trigger and level

- **Trigger:** `BRIDGE artifact-timeout: cause=submit_wedged ... resends=5` for the phase `selfheal-orchestrator`, on the driver `claude-tmux`.
- **Impact:** each claude-tmux seat that booted on 2.1.334 was lost. The walk moved to agy.
- **Level:** record. One CLI update broke every seat of one family at the same time. The 2.1.316 update did the same ([the bypass dialog record](2026-11-02-a-claude-update-showed-a-bypass-dialog-to-every-seat.md)).

## Timeline

| Time (2026-12-03, UTC) | Event | Evidence |
|---|---|---|
| 15:35 to 15:48 | Claude Code updates itself to 2.1.334. | the wave 197 boundary record of the operator |
| 15:48:37 | The run `agent-selfheal-orchestrator-20261203T154837Z-0a57` launches a claude-tmux seat. | `selfheal-orchestrator-launch-error.txt` |
| after 15:48:37 | `auto-respond` sends `Down` (rule `trust_prompt_cursor_on_no`) and `Enter` (rule `trust_prompt_cursor_on_yes`). | `selfheal-orchestrator-launch-error.txt` |
| after 15:48:37 | The bridge prints `REPL prompt (❯) detected` and `prompt delivered`. | `selfheal-orchestrator-launch-error.txt` |
| after 15:48:37 | Submit-verify sends Enter 5 times, then reports `pane looks wedged`. The artifact timeout has `cause=submit_wedged`. | `selfheal-orchestrator-launch-error.txt` |
| 15:49:28 (23:49:28 +08:00) | The fallback seat on agy starts. | `selfheal-orchestrator-pane-watch.json` |

The saved evidence is in `scratchpad/console-queue/evidence-claude-2-1-334-autocompact/`. It holds the files `tmux-final-scrollback.txt`, `selfheal-orchestrator-launch-error.txt` and `selfheal-orchestrator-pane-watch.json`.

## Key logs

```text
[auto-respond] sent keys: Enter (rule=trust_prompt_cursor_on_yes)
[claude-tmux] REPL prompt (❯) detected
[claude-tmux] prompt delivered
[claude-tmux] submit-verify: prompt STILL unsubmitted after 5 re-send(s) — giving up; pane looks wedged
```

The final pane (`tmux-final-scrollback.txt`, lines 28 to 40) shows the notice. It has the options `Apply (all models)`, `Apply (Opus 5.5 only)` and `Keep 1M`. The cursor is on the first option. The footer is `↑/↓ to choose · Esc to close`. The golden copy is `go/internal/bridge/testdata/claude-2-1-334-autocompact-notice-pane.txt`.

## Root cause and contributing factors

- **Root cause 1, no rule for the notice:** `interactive_prompts` of `go/internal/bridge/manifests/claude-tmux.json` had no rule for it. No key answered the notice.
- **Root cause 2, a dialog cursor passed as the REPL prompt:** the boot wait of `bootTmuxREPL` (`go/internal/bridge/driver_tmux_boot.go`) accepts a pane that holds the `prompt_marker` `❯`. The cursor of a dialog is the same character. The wait did not check for a dialog on the screen.
- **Contributing factor, the update is not pinned:** the manifest runs `claude update` at the boundary (`update_argv`). It declares no off switch for the self-updater of claude. A new notice reaches each seat at once.
- **Contributing factor, one answer path:** the 2.1.316 fix covered only the bypass dialog. Each new modal of claude needs a new rule, and an unknown modal had no guard.

## Analysis

- The trust rules worked. The first modal was answered, and the notice appeared after it. The boot wait then saw `❯` and stopped waiting.
- The submit Enter is sound for a REPL. On a notice it does not select `Keep 1M`, because the cursor starts on `Apply (all models)`.

## Approaches taken

1. Three rules that move the cursor to `Keep 1M` and confirm it there. This is the chosen fix. Waves 194 to 196 ran with the 1M compaction. Keeping it leaves the seat behavior of the measured waves unchanged.
2. A rule that sends Esc. Not chosen. Nobody knows if Esc marks the notice as seen, so the notice can come back at each launch.
3. Apply 400k for all models. Not chosen. It changes the compaction of the seats between measured waves.
4. A guard in the boot wait. The manifest key `dialog_footers` lists the footers. A pane whose last line holds a footer is a dialog, and `❯` is not the REPL prompt. The same guard covers the recipe boot (`go/internal/bridge/recipe_adapter.go`). It does not add a second hard-coded list.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The rules `autocompact_notice_cursor_on_apply_all`, `autocompact_notice_cursor_on_apply_model` and `autocompact_notice_cursor_on_keep_1m` in `go/internal/bridge/manifests/claude-tmux.json`. The first two send `Down`. The third sends `Enter`. Each rule is anchored on the footer, like the trust rules.
- The manifest key `dialog_footers` and the method `dialogOnScreen` in `go/internal/bridge/autorespond.go`.
- The tests are in `go/internal/bridge/autocompact_notice_test.go`: `TestAutocompactNotice_TheCursorRulesMoveDownTwiceAndConfirmKeep1M`, `TestAutocompactNotice_TheBootDrivesTheCursorToKeep1MAndNeverConfirmsAnApply`, `TestAutocompactNotice_ADialogWithNoRuleIsNeverTheREPLPrompt`, `TestAutocompactNotice_APlainREPLScreenIsStillDetected` and `TestAutocompactNotice_TheRulesDoNotMatchThisRepositorysOwnFiles`.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when a claude-tmux seat that meets the notice boots to the REPL with no resend of the submit Enter.

## Lessons

- A CLI auto-update at a boundary can break every seat of one family at once. Read `tmux-final-scrollback.txt` of the first failing seat before anything else.
- A glyph that a dialog and the REPL share is not proof of the REPL. The boot wait must refuse a pane that ends in a dialog footer.
- A new modal of claude needs a rule that moves the cursor and confirms it on a verified frame. A rule never presses Esc when the effect of Esc is unknown.
- Open question for the operator: the manifest can stop the self-updater of claude. The agy manifests do this with `auto_update_off_env` (`go/internal/bridge/manifests/agy-tmux.json:19`). The claude-tmux manifest sets none (`default_env` is at `go/internal/bridge/manifests/claude-tmux.json:40`, `update_argv` at line 18).
