package hostpressure

import (
	"context"
	"os"
	"runtime"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const systemToolTimeout = 800 * time.Millisecond

func SystemRun(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), systemToolTimeout)
	defer cancel()
	return sysexec.Command(ctx, name, args...).Output()
}

func SystemLoadReader() func() (Reading, error) {
	return Reader{ReadFile: os.ReadFile, Run: SystemRun, CPUs: runtime.NumCPU}.ReadLoad
}

func SystemReader() func() (Reading, error) {
	return Reader{ReadFile: os.ReadFile, Run: SystemRun, CPUs: runtime.NumCPU}.Read
}
