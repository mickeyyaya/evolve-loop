//go:build !darwin && !linux

package termtest

import (
	"os"
	"testing"
)

func OpenPTY(t testing.TB) (master, slave *os.File) {
	t.Helper()
	t.Skip("no pty on this platform")
	return nil, nil
}
