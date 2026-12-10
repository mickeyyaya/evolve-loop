package bridge

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/clihealth"
)

const autocompactNoticeGolden = "testdata/claude-2-1-334-autocompact-notice-pane.json"

type autocompactCursor int

const (
	cursorOnApplyAll autocompactCursor = iota
	cursorOnApplyModel
	cursorOnKeep1M
)

func autocompactFrame(t *testing.T, cursor autocompactCursor) string {
	t.Helper()
	raw, err := os.ReadFile(autocompactNoticeGolden)
	if err != nil {
		t.Fatalf("read golden pane: %v", err)
	}
	var fixture struct {
		Pane string `json:"pane"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode golden pane: %v", err)
	}
	golden := fixture.Pane
	const (
		allOn    = "  ❯ Apply (all models)\n    Apply (Opus 5.5 only)\n    Keep 1M\n"
		modelOn  = "    Apply (all models)\n  ❯ Apply (Opus 5.5 only)\n    Keep 1M\n"
		keepOn   = "    Apply (all models)\n    Apply (Opus 5.5 only)\n  ❯ Keep 1M\n"
		bodyHave = "  ❯ Apply (all models)\n    Apply (Opus 5.5 only)\n    Keep 1M\n"
	)
	if !strings.Contains(golden, bodyHave) {
		t.Fatalf("the golden pane lost its option list")
	}
	switch cursor {
	case cursorOnApplyModel:
		return strings.Replace(golden, allOn, modelOn, 1)
	case cursorOnKeep1M:
		return strings.Replace(golden, allOn, keepOn, 1)
	}
	return golden
}

type autocompactPane struct {
	t            *testing.T
	launched     bool
	dialog       bool
	cursor       autocompactCursor
	downs        int
	enters       int
	entersOnPick int
	readySeen    bool
	readyOnREPL  bool
	staticFrame  string
}

func (f *autocompactPane) HasSession(context.Context, string) bool            { return false }
func (f *autocompactPane) NewSession(context.Context, string, int, int) error { return nil }
func (f *autocompactPane) LoadBuffer(context.Context, string, string) error   { return nil }
func (f *autocompactPane) PasteBuffer(context.Context, string) error          { return nil }
func (f *autocompactPane) KillSession(context.Context, string) error          { return nil }

func (f *autocompactPane) SendKeys(_ context.Context, _, keys string, enter bool) error {
	switch {
	case keys == "/exit" && enter:
		f.readySeen = true
		f.readyOnREPL = f.launched && !f.dialog
	case enter && !f.launched && isClaudeLaunchLine(keys):
		f.launched, f.dialog = true, true
	case keys == "Down" && !enter && f.dialog:
		f.downs++
		f.cursor = (f.cursor + 1) % 3
	case keys == "" && enter && f.dialog:
		f.enters++
		if f.cursor != cursorOnKeep1M {
			f.entersOnPick++
		}
		f.dialog = false
	}
	return nil
}

func (f *autocompactPane) CapturePane(context.Context, string, int) (string, error) {
	switch {
	case !f.launched:
		return paneShellPrompt, nil
	case f.staticFrame != "":
		return f.staticFrame, nil
	case f.dialog:
		return autocompactFrame(f.t, f.cursor), nil
	}
	return claudeREPLFrame, nil
}

func (f *autocompactPane) PaneCommand(context.Context, string) (string, error) {
	if !f.launched {
		return "zsh", nil
	}
	return "claude", nil
}

func claudeRules(t *testing.T) []ManifestPrompt {
	t.Helper()
	m, err := LoadManifest("claude-tmux")
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	return m.InteractivePrompts
}

func TestAutocompactNotice_TheCursorRulesMoveDownTwiceAndConfirmKeep1M(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		cursor     autocompactCursor
		wantAction string
	}{
		{"cursor on Apply (all models)", cursorOnApplyAll, "send:Down"},
		{"cursor on Apply (Opus 5.5 only)", cursorOnApplyModel, "send:Down"},
		{"cursor on Keep 1M", cursorOnKeep1M, "send:Enter"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, rc := decideAutoRespond(autocompactFrame(t, tc.cursor), claudeRules(t), map[string]int{}, false)

			if action != tc.wantAction || rc != 1 {
				t.Fatalf("decision = (%q, %d), want (%q, 1)", action, rc, tc.wantAction)
			}
		})
	}
}

func autocompactFreshBootFrame(t *testing.T, cursor autocompactCursor) string {
	t.Helper()
	const pastedTail = "\n  Waiting in the prompt: [Pasted text #1 +155 lines]\n\n  ↑/↓ to choose · Esc to close\n\n\n\n"
	frame := autocompactFrame(t, cursor)
	if !strings.HasSuffix(frame, pastedTail) {
		t.Fatalf("setup: the golden pane no longer ends in the pasted-prompt footer")
	}
	return strings.TrimSuffix(frame, pastedTail) + "\n  Enter to confirm · Esc to close · Closes in 2s\n"
}

func TestAutocompactNotice_TheFreshBootFooterWithACountdownIsAnsweredTheSameWay(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		cursor     autocompactCursor
		wantAction string
	}{
		{"cursor on Apply (all models)", cursorOnApplyAll, "send:Down"},
		{"cursor on Apply (Opus 5.5 only)", cursorOnApplyModel, "send:Down"},
		{"cursor on Keep 1M", cursorOnKeep1M, "send:Enter"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, rc := decideAutoRespond(autocompactFreshBootFrame(t, tc.cursor), claudeRules(t), map[string]int{}, false)

			if action != tc.wantAction || rc != 1 {
				t.Fatalf("decision = (%q, %d), want (%q, 1)", action, rc, tc.wantAction)
			}
		})
	}
}

func TestAutocompactNotice_NoRuleFiresOnceTheFooterIsNotTheLastLine(t *testing.T) {
	t.Parallel()
	cursors := map[string]autocompactCursor{
		"Apply (all models)":    cursorOnApplyAll,
		"Apply (Opus 5.5 only)": cursorOnApplyModel,
		"Keep 1M":               cursorOnKeep1M,
	}
	for name, cursor := range cursors {
		t.Run("a live REPL prompt below the dismissed notice, cursor on "+name, func(t *testing.T) {
			pane := autocompactFreshBootFrame(t, cursor) + "❯ \n"

			if action, rc := decideAutoRespond(pane, claudeRules(t), map[string]int{}, false); action != "noop" || rc != 0 {
				t.Fatalf("decision = (%q, %d), want (noop, 0): a key must never reach the live REPL", action, rc)
			}
		})
		t.Run("a footer without Esc to close, cursor on "+name, func(t *testing.T) {
			pane := strings.Replace(autocompactFreshBootFrame(t, cursor), " · Esc to close", " · Esc to cancel", 1)

			if action, rc := decideAutoRespond(pane, claudeRules(t), map[string]int{}, false); action != "noop" || rc != 0 {
				t.Fatalf("decision = (%q, %d), want (noop, 0): only the notice footer is answered", action, rc)
			}
		})
	}
}

func TestAutocompactNotice_AnotherModelNameOnTheSecondOptionStillMovesDown(t *testing.T) {
	t.Parallel()
	pane := strings.Replace(autocompactFrame(t, cursorOnApplyModel), "❯ Apply (Opus 5.5 only)", "❯ Apply (Sonnet 5.5 only)", 1)
	if !strings.Contains(pane, "❯ Apply (Sonnet 5.5 only)") || strings.Contains(pane, "Apply (Opus 5.5 only)") {
		t.Fatalf("setup: the second option must name another model; pane option list lost its shape")
	}

	action, rc := decideAutoRespond(pane, claudeRules(t), map[string]int{}, false)

	if action != "send:Down" || rc != 1 {
		t.Fatalf("decision = (%q, %d), want (send:Down, 1)", action, rc)
	}
}

func TestAutocompactNotice_TheBootDrivesTheCursorToKeep1MAndNeverConfirmsAnApply(t *testing.T) {
	t.Parallel()
	pane := &autocompactPane{t: t}

	rc, stderr := bootClaudeThroughTrustDialog(t, pane)

	if pane.entersOnPick != 0 {
		t.Fatalf("Enter confirmed an Apply option %d time(s); the seat must keep 1M; stderr=%q", pane.entersOnPick, stderr)
	}
	if pane.downs != 2 || pane.enters != 1 {
		t.Fatalf("keys = %d Down, %d Enter; want 2 Down (Apply all, Apply Opus, Keep 1M) and 1 Enter", pane.downs, pane.enters)
	}
	if rc != ExitOK || !pane.readyOnREPL {
		t.Fatalf("boot = rc %d, ready on the REPL = %v; want ExitOK declared on the REPL; stderr=%q", rc, pane.readyOnREPL, stderr)
	}
}

func TestAutocompactNotice_ADialogWithNoRuleIsNeverTheREPLPrompt(t *testing.T) {
	t.Parallel()
	unknown := strings.Replace(autocompactFrame(t, cursorOnApplyAll), "❯ Apply (all models)", "❯ Some future choice", 1)
	if _, rc := decideAutoRespond(unknown, claudeRules(t), map[string]int{}, false); rc != 0 {
		t.Fatalf("the fixture must match no rule, got rc %d", rc)
	}
	pane := &autocompactPane{t: t, staticFrame: unknown}
	pane.launched = true

	rc, stderr := bootClaudeThroughTrustDialog(t, pane)

	if rc != ExitREPLBootTimeout || !clihealth.IsBootTimeoutExitCode(rc) {
		t.Fatalf("rc = %d, want ExitREPLBootTimeout: a dialog cursor is not the REPL prompt; stderr=%q", rc, stderr)
	}
	if strings.Contains(stderr, "REPL prompt (❯) detected") {
		t.Fatalf("the dialog cursor was taken for the REPL prompt; stderr=%q", stderr)
	}
}

func TestAutocompactNotice_TheRecipeDriverNeverTakesADialogCursorForTheREPLPrompt(t *testing.T) {
	t.Parallel()
	unknown := strings.Replace(autocompactFrame(t, cursorOnApplyAll), "❯ Apply (all models)", "❯ Some future choice", 1)
	if _, rc := decideAutoRespond(unknown, claudeRules(t), map[string]int{}, false); rc != 0 {
		t.Fatalf("the fixture must match no rule, got rc %d", rc)
	}
	tx := &fakeTmux{paneSeq: []string{unknown}}
	d := newTestRecipeDriver(t, tx, "claude-tmux", "sess")

	err := d.EnsureSession(context.Background())

	if err == nil {
		t.Fatal("EnsureSession returned nil: the dialog cursor was taken for the REPL prompt")
	}
}

func TestAutocompactNotice_APlainREPLScreenIsStillDetected(t *testing.T) {
	t.Parallel()
	pane := &autocompactPane{t: t, staticFrame: claudeREPLFrame}

	rc, stderr := bootClaudeThroughTrustDialog(t, pane)

	if rc != ExitOK || !strings.Contains(stderr, "REPL prompt (❯) detected") {
		t.Fatalf("rc = %d; want ExitOK with the REPL prompt detected; stderr=%q", rc, stderr)
	}
}

func TestAutocompactNotice_TheManifestHoldsTheDialogFooters(t *testing.T) {
	t.Parallel()
	m, err := LoadManifest("claude-tmux")
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	for _, want := range []string{"to choose · Esc to close", "Enter to confirm"} {
		found := false
		for _, f := range m.DialogFooters {
			found = found || f == want
		}
		if !found {
			t.Errorf("dialog_footers = %q lacks %q", m.DialogFooters, want)
		}
	}
}

func TestAutocompactNotice_DialogOnScreenJudgesTheLastLineOnly(t *testing.T) {
	t.Parallel()
	ar := &autoResponder{dialogFooters: []string{"to choose · Esc to close", "Enter to confirm"}}
	quoted := "docs say: ↑/↓ to choose · Esc to close\n" + claudeREPLFrame
	cases := []struct {
		name string
		pane string
		want bool
	}{
		{"the golden dialog", autocompactFrame(t, cursorOnApplyAll), true},
		{"the golden dialog above space-padded blank lines", autocompactFrame(t, cursorOnApplyAll) + "   \n\t\n", true},
		{"the trust dialog", trustDialogCursorOnNo, true},
		{"a REPL that quotes a footer above its end", quoted, false},
		{"a footer on the line above the last line", "docs say: ↑/↓ to choose · Esc to close\n❯ ", false},
		{"an empty pane", "", false},
	}
	for _, tc := range cases {
		if got := ar.dialogOnScreen(tc.pane); got != tc.want {
			t.Errorf("%s: dialogOnScreen = %v, want %v", tc.name, got, tc.want)
		}
	}
	var none *autoResponder
	if none.dialogOnScreen(autocompactFrame(t, cursorOnApplyAll)) {
		t.Errorf("a nil responder judges no dialog")
	}
}

func TestAutocompactNotice_TheRulesDoNotMatchThisRepositorysOwnFiles(t *testing.T) {
	t.Parallel()
	var rules []ManifestPrompt
	for _, p := range claudeRules(t) {
		if strings.HasPrefix(p.Name, "autocompact_notice") {
			rules = append(rules, p)
		}
	}
	if len(rules) != 3 {
		t.Fatalf("expected the 3 autocompact rules, got %d", len(rules))
	}
	files := []string{
		"autocompact_notice_test.go",
		autocompactNoticeGolden,
		"manifests/claude-tmux.json",
		"../../../docs/incidents/2026-12-03-claude-2-1-334-autocompact-notice.md",
	}
	requireNoRuleFiresAtAnyPaneBottom(t, rules, files)
}

func TestAutocompactNotice_LowercaseFooterKeepsEachRule(t *testing.T) {
	t.Parallel()
	m, err := LoadManifest("claude-tmux")
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	cases := []struct {
		name   string
		cursor autocompactCursor
		want   string
	}{
		{"autocompact_notice_cursor_on_apply_all", cursorOnApplyAll, "send:Down"},
		{"autocompact_notice_cursor_on_apply_model", cursorOnApplyModel, "send:Down"},
		{"autocompact_notice_cursor_on_keep_1m", cursorOnKeep1M, "send:Enter"},
	}
	for _, tc := range cases {
		pane := strings.Replace(autocompactFrame(t, tc.cursor), "to choose · Esc to close", "to choose · esc to close", 1)
		counts := map[string]int{}
		if a, rc := decideAutoRespond(pane, m.InteractivePrompts, counts, false); a != tc.want || rc != 1 || counts[tc.name] != 1 {
			t.Errorf("%s with a lowercase footer = (%q,%d) counts=%v, want (%q,1) from that rule", tc.name, a, rc, counts, tc.want)
		}
	}
}
