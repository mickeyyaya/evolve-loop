//go:build darwin || linux

package termtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type ptyAbortSentinel struct{}

type ptyRecordingTB struct {
	testing.TB
	skipped  bool
	skipMsg  string
	failed   bool
	fatalMsg string
	cleanups []func()
}

func (r *ptyRecordingTB) Helper() {}

func (r *ptyRecordingTB) Cleanup(fn func()) {
	r.cleanups = append(r.cleanups, fn)
}

func (r *ptyRecordingTB) Skipf(format string, args ...any) {
	r.skipped = true
	r.skipMsg = fmt.Sprintf(format, args...)
	panic(ptyAbortSentinel{})
}

func (r *ptyRecordingTB) Fatalf(format string, args ...any) {
	r.failed = true
	r.fatalMsg = fmt.Sprintf(format, args...)
	panic(ptyAbortSentinel{})
}

func (r *ptyRecordingTB) runCleanups() {
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
}

func runOpenPTY(t *testing.T, ptmxPath string, unlock func(*os.File) (string, error)) *ptyRecordingTB {
	t.Helper()
	rec := &ptyRecordingTB{TB: t}
	defer rec.runCleanups()
	func() {
		defer func() {
			if p := recover(); p != nil {
				if _, ok := p.(ptyAbortSentinel); !ok {
					panic(p)
				}
			}
		}()
		openPTY(rec, ptmxPath, os.OpenFile, unlock)
	}()
	return rec
}

func TestOpenPTY_FailurePathsSkipOrFatal(t *testing.T) {
	t.Parallel()
	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("missing ptmx skips", func(t *testing.T) {
		t.Parallel()
		rec := runOpenPTY(t, filepath.Join(t.TempDir(), "missing-ptmx"), unlockSlave)
		if !rec.skipped || rec.failed || !strings.Contains(rec.skipMsg, "no pty available") {
			t.Fatalf("got skipped=%v(%q) failed=%v(%q), want skip", rec.skipped, rec.skipMsg, rec.failed, rec.fatalMsg)
		}
	})

	t.Run("non-pty fails unlock ioctl", func(t *testing.T) {
		t.Parallel()
		rec := runOpenPTY(t, plain, unlockSlave)
		if rec.skipped || !rec.failed || !strings.Contains(rec.fatalMsg, "unlock pty") {
			t.Fatalf("got skipped=%v(%q) failed=%v(%q), want unlock pty fatal", rec.skipped, rec.skipMsg, rec.failed, rec.fatalMsg)
		}
	})

	t.Run("missing slave path fails open", func(t *testing.T) {
		t.Parallel()
		missingSlave := filepath.Join(t.TempDir(), "missing-slave")
		rec := runOpenPTY(t, plain, func(*os.File) (string, error) { return missingSlave, nil })
		if rec.skipped || !rec.failed || !strings.Contains(rec.fatalMsg, "open pty slave") {
			t.Fatalf("got skipped=%v(%q) failed=%v(%q), want open pty slave fatal", rec.skipped, rec.skipMsg, rec.failed, rec.fatalMsg)
		}
	})
}
