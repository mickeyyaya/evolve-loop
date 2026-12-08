package gcpolicy_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
)

func TestLogRunIDOfLoopLog_TakesTheRunIDFromTheLoopLogPath(t *testing.T) {
	t.Parallel()
	evolveDir := filepath.Join(t.TempDir(), ".evolve")
	made := gcpolicy.LogRunID(time.Date(2026, 12, 9, 10, 15, 0, 0, time.UTC))

	got, ok := gcpolicy.LogRunIDOfLoopLog(gcpolicy.LoopLogPath(evolveDir, made))

	if !ok || got != made {
		t.Fatalf("LogRunIDOfLoopLog(LoopLogPath(.., %q)) = (%q, %v), want the same run id", made, got, ok)
	}
}

func TestLogRunIDOfLoopLog_APathOutsideTheRunDirLayoutHasNoRunID(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"a file other than the loop log": "/p/.evolve/logs/20261209T101500Z/dispatch.log",
		"no run dir":                     "/p/.evolve/logs/loop.log",
		"a dir that is not a run id":     "/p/.evolve/logs/not-a-run/loop.log",
		"a legacy run dir":               "/p/.evolve/logs/20261209T101500Z-legacy/loop.log",
		"a run dir outside the logs dir": "/p/.evolve/other/20261209T101500Z/loop.log",
		"a bare file name":               "loop.log",
		"an empty path":                  "",
	}
	for name, path := range cases {
		if got, ok := gcpolicy.LogRunIDOfLoopLog(path); ok || got != "" {
			t.Errorf("%s: LogRunIDOfLoopLog(%q) = (%q, %v), want no run id", name, path, got, ok)
		}
	}
}
