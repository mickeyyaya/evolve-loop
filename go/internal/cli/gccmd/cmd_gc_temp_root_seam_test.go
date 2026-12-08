package gccmd

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestHarness_ARunBuiltByTheHarnessNeverReachesTheRealTempRoot(t *testing.T) {
	r := newGCRun(context.Background(), true, io.Discard, io.Discard, testDeps())

	if r.tempRoot == "" || r.tempRoot == os.TempDir() {
		t.Fatalf("temp root %q is empty or the host temp root %q", r.tempRoot, os.TempDir())
	}
	if rel, err := filepath.Rel(os.TempDir(), r.tempRoot); err != nil || rel == "." {
		t.Errorf("temp root %q is not a private directory below the host temp root: rel=%q err=%v", r.tempRoot, rel, err)
	}
}

func TestHarness_UseTempRootRedirectsEveryRunBuiltAfterIt(t *testing.T) {
	dir := t.TempDir()
	useTempRoot(t, dir)

	if got := newGCRun(context.Background(), true, io.Discard, io.Discard, testDeps()).tempRoot; got != dir {
		t.Errorf("temp root = %q, want %q", got, dir)
	}
}
