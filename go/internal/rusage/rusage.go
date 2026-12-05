package rusage

import (
	"os"
	"runtime"
)

const (
	bytesPerMB     = 1 << 20
	kilobytesPerMB = 1 << 10
)

type Usage struct {
	UserS          float64
	SystemS        float64
	PeakRSSMB      float64
	BlockIn        int64
	BlockOut       int64
	CtxVoluntary   int64
	CtxInvoluntary int64
}

func Of(ps *os.ProcessState) (Usage, bool) {
	if ps == nil {
		return Usage{}, false
	}
	return usageOf(ps, runtime.GOOS)
}

func PeakRSSMB(raw int64, goos string) float64 {
	if goos == "darwin" {
		return float64(raw) / bytesPerMB
	}
	return float64(raw) / kilobytesPerMB
}
