package gccmd

import (
	"fmt"
	"os"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/tmuxtest"
)

func TestMain(m *testing.M) {
	for _, name := range ipcenv.CellMarkers() {
		if err := os.Unsetenv(name); err != nil {
			fmt.Fprintf(os.Stderr, "TestMain: unset %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	os.Exit(tmuxtest.Main(m))
}
