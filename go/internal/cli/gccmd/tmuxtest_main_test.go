package gccmd

import (
	"fmt"
	"os"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/testhost"
	"github.com/mickeyyaya/evolve-loop/go/internal/tmuxtest"
)

func TestMain(m *testing.M) {
	restoreHostState, err := testhost.IsolateHostState()
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	for _, name := range ipcenv.CellMarkers() {
		if err := os.Unsetenv(name); err != nil {
			fmt.Fprintf(os.Stderr, "TestMain: unset %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	tempRoot, err := os.MkdirTemp("", "gccmd-temp-root")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	testTempRoot = tempRoot
	code := tmuxtest.Main(m)
	_ = os.RemoveAll(tempRoot)
	if n := hostGhRefusals.Load(); n > 0 {
		fmt.Fprintf(os.Stderr, "TestMain: %d call(s) of the host gh were refused; give each gh route of the test a fake\n", n)
		if code == 0 {
			code = 1
		}
	}
	if err := restoreHostState(); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: restore host state: %v\n", err)
	}
	os.Exit(code)
}
