//go:build unix

package rusage

import (
	"os"
	"syscall"
)

const (
	secondsPerMicro  = 1e-6
	signalExitOffset = 128
)

func usageOf(ps *os.ProcessState, goos string) (Usage, bool) {
	ru, ok := ps.SysUsage().(*syscall.Rusage)
	if !ok || ru == nil {
		return Usage{}, false
	}
	return Usage{
		UserS:          tvSeconds(ru.Utime),
		SystemS:        tvSeconds(ru.Stime),
		PeakRSSMB:      PeakRSSMB(int64(ru.Maxrss), goos),
		BlockIn:        int64(ru.Inblock),
		BlockOut:       int64(ru.Oublock),
		CtxVoluntary:   int64(ru.Nvcsw),
		CtxInvoluntary: int64(ru.Nivcsw),
	}, true
}

func tvSeconds(tv syscall.Timeval) float64 {
	return float64(tv.Sec) + float64(tv.Usec)*secondsPerMicro
}

func ExitCode(ps *os.ProcessState) int {
	if ps == nil {
		return -1
	}
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return signalExitOffset + int(ws.Signal())
	}
	return ps.ExitCode()
}
