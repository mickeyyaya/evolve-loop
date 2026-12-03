//go:build darwin || linux

package termtest

import (
	"os"
	"testing"
)

func OpenPTY(t testing.TB) (master, slave *os.File) {
	t.Helper()
	return openPTY(t, "/dev/ptmx", os.OpenFile, unlockSlave)
}

func openPTY(t testing.TB, ptmxPath string, open func(string, int, os.FileMode) (*os.File, error), unlock func(*os.File) (string, error)) (master, slave *os.File) {
	t.Helper()
	master, err := open(ptmxPath, os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pty available: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	path, err := unlock(master)
	if err != nil {
		t.Fatalf("unlock pty: %v", err)
	}
	slave, err = open(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open pty slave: %v", err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	return master, slave
}
