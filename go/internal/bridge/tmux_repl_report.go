package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func writeTokenUsage(workspace string, peakTokens int) {
	if peakTokens < 0 {
		peakTokens = 0
	}
	data, err := json.MarshalIndent(struct {
		PeakTokens int `json:"peak_tokens"`
	}{PeakTokens: peakTokens}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(workspace, "token-usage.json"), append(data, '\n'), 0o644)
}

func tmuxNonClaudePreflight(name string, cfg *Config, deps Deps) (int, bool) {
	pfx := "[" + name + "]"
	if cfg.PermissionMode != "" {
		fmt.Fprintf(deps.Stderr, "%s permission_mode='%s' is not supported on this CLI\n", pfx, cfg.PermissionMode)
		fmt.Fprintf(deps.Stderr, "%s Only claude-p and claude-tmux drivers support --permission-mode.\n", pfx)
		return ExitBadFlags, true
	}
	if cfg.StreamOutput {
		fmt.Fprintf(deps.Stderr, "%s NOTE: stream_output=true is not supported on this CLI — no-op\n", pfx)
	}
	if cfg.SessionName != "" {
		fmt.Fprintf(deps.Stderr, "%s --session-name='%s' is not supported on this CLI in v0.5\n", pfx, cfg.SessionName)
		fmt.Fprintf(deps.Stderr, "%s Only claude-tmux supports named/resumable sessions; use --cli=claude-tmux or omit --session-name.\n", pfx)
		return ExitBadFlags, true
	}
	if !cfg.AllowBypass {
		fmt.Fprintf(deps.Stderr, "%s safety gate: --allow-bypass is required\n", pfx)
		return ExitSafetyGate, true
	}
	return 0, false
}

type escalationReport struct {
	Phase     string `json:"phase"`
	Cycle     int    `json:"cycle"`
	ElapsedS  int    `json:"elapsed_s"`
	IntervalS int    `json:"interval_s"`
	Attempt   int    `json:"attempt"`
	StopKind  string `json:"stop_kind"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
	FinalPane string `json:"final_pane"`

	FailureClass string            `json:"failure_class,omitempty"`
	Rounds       []stopReviewRound `json:"rounds,omitempty"`
	Worktree     string            `json:"worktree,omitempty"`
	ItemIDs      []string          `json:"item_ids,omitempty"`
}

func writeEscalationReportWith(workspace string, report escalationReport) error {
	f, err := os.Create(filepath.Join(workspace, fmt.Sprintf("%s-escalation-report.json", report.Phase)))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return errors.Join(enc.Encode(report), f.Close())
}
