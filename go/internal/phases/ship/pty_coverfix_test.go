package ship

import (
	"os"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/term/termtest"
)

func openPTYForCoverfix(t *testing.T) (master, slave *os.File) {
	t.Helper()
	return termtest.OpenPTY(t)
}
