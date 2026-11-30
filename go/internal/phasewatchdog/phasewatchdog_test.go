package phasewatchdog

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/test/fixtures"
)

func tempWorkspace(t *testing.T) string {
	t.Helper()
	return fixtures.NewWorkspace(t).Build().Root
}

func TestRun_RejectsBadInputs(t *testing.T) {
	t.Parallel()
	ws := tempWorkspace(t)
	tests := []struct {
		name string
		cfg  Config
	}{
		{"no-workspace", Config{TargetPGID: 1, Cycle: 1}},
		{"bad-workspace", Config{Workspace: "/nonexistent-xyz", TargetPGID: 1, Cycle: 1}},
		{"zero-pgid", Config{Workspace: ws, TargetPGID: 0, Cycle: 1}},
		{"negative-pgid", Config{Workspace: ws, TargetPGID: -5, Cycle: 1}},
		{"zero-cycle", Config{Workspace: ws, TargetPGID: 1, Cycle: 0}},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var b bytes.Buffer
			if rc := Run(tc.cfg, &b); rc != ExitInvalidArg {
				t.Errorf("got rc=%d want %d (log=%s)", rc, ExitInvalidArg, b.String())
			}
		})
	}
}

func TestRun_DisabledShortCircuits(t *testing.T) {
	t.Parallel()
	ws := tempWorkspace(t)
	var b bytes.Buffer
	rc := Run(Config{
		Workspace: ws, TargetPGID: 1, Cycle: 1,
		Disabled: true,
	}, &b)
	if rc != ExitOK {
		t.Errorf("disabled should exit 0, got %d", rc)
	}
	if !strings.Contains(b.String(), "policy disables watchdog") {
		t.Errorf("missing disable log: %s", b.String())
	}
}

func TestReadPhase_MissingFile(t *testing.T) {
	t.Parallel()
	if p := readPhase("/nonexistent"); p != "" {
		t.Errorf("got %q, want empty", p)
	}
}

func TestReadPhase_BadJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "cs.json")
	if err := os.WriteFile(p, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readPhase(p); got != "" {
		t.Errorf("bad json should give empty, got %q", got)
	}
}

func TestReadPhase_OK(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "cs.json")
	if err := os.WriteFile(p, []byte(`{"phase":"audit","other":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readPhase(p); got != "audit" {
		t.Errorf("got %q, want audit", got)
	}
}

func TestAppendAbnormalEvent_BadWorkspaceNoop(t *testing.T) {
	t.Parallel()
	ws := filepath.Join(t.TempDir(), "absent")
	appendAbnormalEvent(ws, "x", time.Now)
	if _, err := os.Stat(ws); !os.IsNotExist(err) {
		t.Errorf("missing workspace must stay absent, stat err = %v", err)
	}
}

func TestMtimeUnix_EmptyPathIsZero(t *testing.T) {
	t.Parallel()
	if m := mtimeUnix(""); m != 0 {
		t.Errorf("empty path → 0, got %d", m)
	}
}

func TestMtimeUnix_StatErrorIsZero(t *testing.T) {
	t.Parallel()
	if m := mtimeUnix(filepath.Join(t.TempDir(), "absent.json")); m != 0 {
		t.Errorf("non-existent path → 0 (stat error branch), got %d", m)
	}
}

func TestMtimeUnix_ReturnsModTime(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "f.json")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(p, want, want); err != nil {
		t.Fatal(err)
	}
	if got := mtimeUnix(p); got != want.Unix() {
		t.Errorf("mtimeUnix=%d, want %d", got, want.Unix())
	}
}

func TestAppendAbnormalEvent_NilNowUsesWallClock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appendAbnormalEvent(dir, "idle_s=42", nil)
	body, err := os.ReadFile(filepath.Join(dir, "abnormal-events.jsonl"))
	if err != nil {
		t.Fatalf("event must be written even with nil now: %v", err)
	}
	if !strings.Contains(string(body), `"timestamp"`) {
		t.Errorf("nil-now event must still carry a timestamp; got %s", body)
	}
}

func TestAppendAbnormalEvent_OpenFileErrorNoop(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "abnormal-events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	appendAbnormalEvent(dir, "idle_s=1", time.Now)
	info, err := os.Stat(filepath.Join(dir, "abnormal-events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Errorf("append target should remain a directory (OpenFile error path)")
	}
}

func TestDefaultKillPgrp_Signal0Succeeds(t *testing.T) {
	t.Parallel()
	pgid, err := syscall.Getpgid(os.Getpid())
	if err != nil {
		t.Skipf("Getpgid unavailable: %v", err)
	}
	if err := defaultKillPgrp(pgid, syscall.Signal(0)); err != nil {
		t.Errorf("signal-0 existence probe of own pgid should succeed, got %v", err)
	}
}

func TestAppendAbnormalEvent_WritesLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appendAbnormalEvent(dir, "idle_s=900", time.Now)
	body, err := os.ReadFile(filepath.Join(dir, "abnormal-events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "stall-detected") {
		t.Errorf("missing event_type: %s", body)
	}
	if !strings.Contains(string(body), "idle_s=900") {
		t.Errorf("missing details: %s", body)
	}
}
