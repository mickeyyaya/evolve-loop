package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
)

func hostFolderOutsideEveryTestRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", "zz-host-folder-")
	if err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestTestBinarySocketReaper_SparesADeadOwnerSocketInAHostFolder(t *testing.T) {
	host := hostFolderOutsideEveryTestRoot(t)
	t.Setenv("TMUX_TMPDIR", host)
	t.Setenv("TMPDIR", t.TempDir())
	socketDir := bridge.TmuxSocketDir()
	if err := os.MkdirAll(socketDir, 0o700); err != nil {
		t.Fatal(err)
	}
	deadOwnerSocket := filepath.Join(socketDir, fmt.Sprintf("evolve-bridge-p%d", deadBridgePID))
	if err := os.WriteFile(deadOwnerSocket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	reapers := gccmd.ActiveReapers()
	if reapers.Sockets == nil {
		t.Fatal("the test binary installs no socket reaper")
	}

	rep := reapers.Sockets(context.Background())

	if len(rep.Killed) != 0 {
		t.Errorf("the socket reaper of the test binary killed %v in a folder that is not a test folder, want killed=0", rep.Killed)
	}
	if _, err := os.Stat(deadOwnerSocket); err != nil {
		t.Errorf("the dead-owner socket in the host folder is gone (stat err=%v): the test reaper reached outside the test folder", err)
	}
}
