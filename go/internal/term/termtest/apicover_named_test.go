package termtest

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/term"
)

func TestOpenPTY_SlaveIsATerminalAndMasterAcceptsInput(t *testing.T) {
	master, slave := OpenPTY(t)
	if !term.IsTerminal(slave) {
		t.Error("the pty slave did not read as a terminal")
	}
	if _, err := master.WriteString("x\n"); err != nil {
		t.Errorf("the pty master refused a write: %v", err)
	}
}
