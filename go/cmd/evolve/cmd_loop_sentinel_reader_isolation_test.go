package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

func seedOwnerDeadBridgeSocket(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Error(err)
		}
	})
}

func TestProductionSentinelReader_ASocketAnotherTestLeakedIntoTheProcessTmuxDirIsNotCounted(t *testing.T) {
	seedOwnerDeadBridgeSocket(t, bridge.TmuxSocketDir(), "evolve-bridge-p2147483645")
	t.Run("sentinel reader", TestProductionSentinelReader_CountsOwnerDeadServersAndFinishedCycleOrphansWithoutKilling)
}

func TestProductionSentinelReader_ASocketOfAnotherTestBinaryInTheSharedRegistryIsNotCounted(t *testing.T) {
	foreignProcessDir := filepath.Join(t.TempDir(), "tmux-foreign")
	seedOwnerDeadBridgeSocket(t, foreignProcessDir, "evolve-bridge-p2147483644")
	if err := swarm.RegisterTestSocketDir(foreignProcessDir); err != nil {
		t.Fatal(err)
	}
	t.Run("sentinel reader", TestProductionSentinelReader_CountsOwnerDeadServersAndFinishedCycleOrphansWithoutKilling)
}
