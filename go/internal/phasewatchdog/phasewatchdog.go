// Package phasewatchdog kills the process group of a phase that shows no file activity for too long.
// See docs/architecture/packages/internal-phasewatchdog.md.
package phasewatchdog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchevents"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

type Waiter interface {
	Arm(targets wake.Targets) error
	Wait(ctx context.Context, deadline time.Time) (wake.Wake, error)
}

type Config struct {
	Workspace      string
	TargetPGID     int
	Cycle          int
	CycleStatePath string
	ProjectRoot    string
	ThresholdS     int
	WarnPct        int
	GraceS         int
	Disabled       bool
	Now            func() time.Time
	Waiter         Waiter
	OpenWaiter     func() (Waiter, error)
	KillPgrp       func(pgid int, sig syscall.Signal) error
}

const (
	ExitOK         = 0
	ExitInvalidArg = 1
	ExitWaitFailed = 2
)

var activityPatterns = []string{"*.log", "*.md", "*.json", "*-observer-events.ndjson"}

type watchdog struct {
	cfg         Config
	logf        func(format string, args ...any)
	warnS       int
	startTime   int64
	phaseStart  int64
	lastPhase   string
	warnEmitted bool
}

func kernelWaiter() (Waiter, error) {
	return wake.New(nil)
}

func Run(cfg Config, stderr io.Writer) int {
	logf := func(format string, args ...any) {
		fmt.Fprintf(stderr, "[phase-watchdog] "+format+"\n", args...)
	}

	if cfg.ThresholdS == 0 {
		cfg.ThresholdS = 600
	}
	if cfg.WarnPct == 0 {
		cfg.WarnPct = 75
	}
	if cfg.GraceS == 0 {
		cfg.GraceS = 10
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.KillPgrp == nil {
		cfg.KillPgrp = defaultKillPgrp
	}
	if cfg.OpenWaiter == nil {
		cfg.OpenWaiter = kernelWaiter
	}

	if cfg.Workspace == "" {
		logf("ERROR: workspace required")
		return ExitInvalidArg
	}
	if info, err := os.Stat(cfg.Workspace); err != nil || !info.IsDir() {
		logf("ERROR: workspace directory does not exist: %s", cfg.Workspace)
		return ExitInvalidArg
	}
	if cfg.TargetPGID <= 0 {
		logf("ERROR: target_pgid must be a positive integer, got: %d", cfg.TargetPGID)
		return ExitInvalidArg
	}
	if cfg.Cycle <= 0 {
		logf("ERROR: cycle must be a positive integer, got: %d", cfg.Cycle)
		return ExitInvalidArg
	}

	if cfg.Disabled {
		logf("observer policy disables watchdog; exiting.")
		return ExitOK
	}

	if cfg.Waiter == nil {
		waiter, err := cfg.OpenWaiter()
		if err != nil {
			logf("ERROR: no kernel wake: %v", err)
			return ExitWaitFailed
		}
		cfg.Waiter = waiter
	}

	logf("started: workspace=%s pgid=%d cycle=%d threshold=%ds warn_pct=%d%%",
		cfg.Workspace, cfg.TargetPGID, cfg.Cycle, cfg.ThresholdS, cfg.WarnPct)

	startTime := cfg.Now().Unix()
	w := &watchdog{cfg: cfg, logf: logf, warnS: cfg.ThresholdS * cfg.WarnPct / 100, startTime: startTime, phaseStart: startTime}
	return w.run()
}

func (w *watchdog) run() int {
	for {
		now := w.cfg.Now().Unix()
		w.trackPhase(now)
		files := w.activityFiles()
		var deadline time.Time
		if best, path := newestOf(files); best > 0 {
			baseline, anchor := w.baseline(best, path)
			idleS := max(now-baseline, 0)
			w.warn(idleS, anchor)
			if int(idleS) >= w.cfg.ThresholdS {
				w.logf("FIRE: idle for %ds >= threshold %ds; last file: %s", idleS, w.cfg.ThresholdS, anchor)
				w.fireSequence(idleS, anchor)
				return ExitOK
			}
			deadline = w.nextDeadline(baseline)
		}
		if err := w.cfg.Waiter.Arm(w.targets(files)); err != nil {
			w.logf("ERROR: cannot watch the workspace: %v", err)
			return ExitWaitFailed
		}
		if _, err := w.cfg.Waiter.Wait(context.Background(), deadline); err != nil {
			w.logf("ERROR: wait failed: %v", err)
			return ExitWaitFailed
		}
	}
}

func (w *watchdog) trackPhase(now int64) {
	current := readPhase(w.cfg.CycleStatePath)
	if current == "" || current == w.lastPhase {
		return
	}
	if w.lastPhase != "" {
		w.logf("phase advance: '%s' → '%s' (resetting baseline to now)", w.lastPhase, current)
	} else {
		w.logf("phase observed: '%s' (baseline anchored to start_time=%d)", current, w.startTime)
	}
	w.phaseStart = now
	w.lastPhase = current
	w.warnEmitted = false
}

func (w *watchdog) baseline(best int64, path string) (int64, string) {
	if w.phaseStart > best {
		return w.phaseStart, fmt.Sprintf("<phase-start anchor (phase=%s)>", w.lastPhase)
	}
	return best, path
}

func (w *watchdog) warn(idleS int64, anchor string) {
	switch {
	case int(idleS) >= w.warnS && !w.warnEmitted:
		w.logf("WARN: idle for %ds (warn threshold %ds); stall threshold %ds; last activity: %s",
			idleS, w.warnS, w.cfg.ThresholdS, anchor)
		w.warnEmitted = true
	case int(idleS) < w.warnS:
		w.warnEmitted = false
	}
}

func (w *watchdog) nextDeadline(baseline int64) time.Time {
	at := baseline + int64(w.cfg.ThresholdS)
	if !w.warnEmitted {
		at = min(at, baseline+int64(w.warnS))
	}
	return time.Unix(at, 0)
}

func (w *watchdog) activityFiles() []string {
	var files []string
	for _, pat := range activityPatterns {
		matches, err := filepath.Glob(filepath.Join(w.cfg.Workspace, pat))
		if err == nil {
			files = append(files, matches...)
		}
	}
	if w.cfg.CycleStatePath != "" {
		files = append(files, w.cfg.CycleStatePath)
	}
	if w.cfg.ProjectRoot != "" {
		files = append(files, filepath.Join(w.cfg.ProjectRoot, ".evolve", "ledger.jsonl"))
	}
	return files
}

func (w *watchdog) targets(files []string) wake.Targets {
	var t wake.Targets
	seen := map[string]bool{}
	for _, dir := range append([]string{w.cfg.Workspace}, parentDirs(files)...) {
		if !seen[dir] && isDir(dir) {
			seen[dir] = true
			t.Dirs = append(t.Dirs, dir)
		}
	}
	for _, f := range files {
		if mtimeUnix(f) > 0 {
			t.Files = append(t.Files, f)
		}
	}
	return t
}

func parentDirs(files []string) []string {
	dirs := make([]string, len(files))
	for i, f := range files {
		dirs[i] = filepath.Dir(f)
	}
	return dirs
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func newestOf(files []string) (int64, string) {
	best := int64(0)
	bestPath := ""
	for _, p := range files {
		if m := mtimeUnix(p); m > best {
			best = m
			bestPath = p
		}
	}
	return best, bestPath
}

func (w *watchdog) fireSequence(idleS int64, lastPath string) {
	cfg := w.cfg
	checkpointTS := cfg.Now().UTC().Format("2006-01-02T15:04:05Z")
	stallEntry := map[string]any{
		"idle_s":          idleS,
		"threshold_s":     cfg.ThresholdS,
		"last_mtime_file": lastPath,
		"checkpoint_ts":   checkpointTS,
	}
	stallBytes, _ := json.Marshal(stallEntry)
	stallFile := filepath.Join(cfg.Workspace, "stall-progress.json")
	tmp := stallFile + ".tmp"
	if err := os.WriteFile(tmp, append(stallBytes, '\n'), 0o644); err == nil {
		_ = os.Rename(tmp, stallFile)
		w.logf("wrote stall-progress.json: %s", stallFile)
	}
	appendAbnormalEvent(cfg.Workspace, fmt.Sprintf("idle_s=%d threshold_s=%d last_file=%s cycle=%d",
		idleS, cfg.ThresholdS, lastPath, cfg.Cycle), cfg.Now)

	w.logf("sending SIGTERM to pgid %d", cfg.TargetPGID)
	_ = cfg.KillPgrp(cfg.TargetPGID, syscall.SIGTERM)

	w.waitGrace(cfg.Now().Add(time.Duration(cfg.GraceS) * time.Second))

	w.logf("sending SIGKILL to pgid %d (post-grace)", cfg.TargetPGID)
	_ = cfg.KillPgrp(cfg.TargetPGID, syscall.SIGKILL)

	w.logf("kill sequence complete for pgid %d", cfg.TargetPGID)
}

func (w *watchdog) waitGrace(until time.Time) {
	for w.cfg.Now().Before(until) {
		if _, err := w.cfg.Waiter.Wait(context.Background(), until); err != nil {
			w.logf("WARN: grace wait failed (%v); sending SIGKILL now", err)
			return
		}
	}
}

func readPhase(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var doc struct {
		Phase string `json:"phase"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ""
	}
	return doc.Phase
}

func mtimeUnix(path string) int64 {
	if path == "" {
		return 0
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.ModTime().Unix()
}

func appendAbnormalEvent(workspace, details string, now func() time.Time) {
	if _, err := os.Stat(workspace); err != nil {
		return
	}
	if now == nil {
		now = time.Now
	}
	entry := map[string]any{
		"event_type":       string(dispatchevents.EventStallDetected),
		"timestamp":        now().UTC().Format("2006-01-02T15:04:05Z"),
		"source_phase":     "phase-watchdog",
		"severity":         string(dispatchevents.SeverityError),
		"details":          details,
		"remediation_hint": "Check agent turn count; reduce scope or increase observer.stall_s in policy.json",
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(workspace, "abnormal-events.jsonl"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.Write(append(b, '\n'))
}

func defaultKillPgrp(pgid int, sig syscall.Signal) error {
	return syscall.Kill(-pgid, sig)
}
